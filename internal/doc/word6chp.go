package doc

import (
	"bytes"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/symbol"
)

// The character properties of a document of Word 6 or 95. A run of
// characters says how it differs from its paragraph's style in a list
// of changes, each a number of one byte and what it sets; the numbers
// and the sizes are this version's own. Read of them: hidden text, text
// a tracked change removed, the formatting given as spans (bold, italic,
// underline, strike-through, super- and subscript), the character style,
// the font (for its code page) and symbols.

// The changes that are read.
const (
	sprm6Removed   = 65  // sprmCFStrikeRM: a tracked change removed the text
	sprm6Style     = 80  // sprmCIstd: the character style
	sprm6Plain     = 83  // sprmCPlain: as the paragraph's style has it
	sprm6Bold      = 85  // sprmCFBold
	sprm6Italic    = 86  // sprmCFItalic
	sprm6Strike    = 87  // sprmCFStrike
	sprm6Vanish    = 92  // sprmCFVanish: hidden text
	sprm6Underline = 94  // sprmCKul: the kind of underline, 0 for none
	sprm6Raised    = 104 // sprmCIss: 1 superscript, 2 subscript
	sprm6Font      = 93  // sprmCFtc: the font, by its number
	// sprmCSymbol: the character 0x28 it is on stands for a character of
	// a font: its length (3), the font's number and the character, in
	// one byte (the form of Word 97's sprmCSymbol before Unicode).
	sprm6Symbol = 74
)

// symbol6 returns the symbol the changes g put at a character 0x28: the
// font's number and the character.
func symbol6(g []byte) (font uint16, char byte, ok bool) {
	walk6(g, func(op byte, arg []byte) {
		if op == sprm6Symbol && len(arg) >= 4 {
			font, char, ok = le.Uint16(arg[1:]), arg[3], true
		}
	})
	return font, char, ok
}

// props6 is what is read of the properties of characters.
type props6 struct {
	bold, italic, strike, underline, vanish bool
	raised                                  byte // 1 superscript, 2 subscript
	font                                    uint16
	hasFont                                 bool
	// own says which formatting (fmtBold and the others) the run's own
	// changes or its character style set: only that is given as spans,
	// not what its paragraph's style gives every run.
	own uint8
}

// apply changes p as one change says, over what the style says.
func (p *props6) apply(op byte, arg []byte, style *props6) {
	switch op {
	case sprm6Bold:
		p.bold = toggle(arg, style.bold)
		setOwn(&p.own, fmtBold, arg)
	case sprm6Italic:
		p.italic = toggle(arg, style.italic)
		setOwn(&p.own, fmtItalic, arg)
	case sprm6Strike:
		p.strike = toggle(arg, style.strike)
		setOwn(&p.own, fmtStrike, arg)
	case sprm6Vanish:
		p.vanish = toggle(arg, style.vanish)
	case sprm6Underline:
		p.underline = arg[0] != 0
		p.own |= fmtUnderline
	case sprm6Raised:
		p.raised = arg[0]
		p.own |= fmtRaised
	case sprm6Font:
		p.font, p.hasFont = le.Uint16(arg), true
	case sprm6Plain:
		*p = *style
		p.own = 0
	}
}

// attrs gives the properties as a span says them. Formatting is said
// only where spans are asked for, and only what the run or its
// character style sets, as go-fast-ooxml reads a .docx file's; hidden
// text always, whatever sets it.
func (p *props6) attrs(spans bool) (a attrs) {
	if p.vanish {
		a.display = gofastcore.DisplayHidden
	}
	if !spans {
		return a
	}
	if p.bold && p.own&fmtBold != 0 {
		a.style |= gofastcore.StyleBold
	}
	if p.italic && p.own&fmtItalic != 0 {
		a.style |= gofastcore.StyleItalic
	}
	if p.underline && p.own&fmtUnderline != 0 {
		a.style |= gofastcore.StyleUnderline
	}
	if p.strike && p.own&fmtStrike != 0 {
		a.style |= gofastcore.StyleStrike
	}
	if p.own&fmtRaised == 0 {
		return a
	}
	switch p.raised {
	case 1:
		a.style |= gofastcore.StyleSuper
	case 2:
		a.style |= gofastcore.StyleSub
	}
	return a
}

// sprm6Size returns the size of what the change with the given number
// sets: -1 where a byte gives its length, -2 for a number that is no
// change to characters. The changes to characters are 65 to 118, and
// those to a picture, which stand among them, 119 to 124. Every run of
// the corpus's documents of this version is read to its end with these
// sizes.
func sprm6Size(op byte) int {
	switch op {
	case 65, 66, 67, 71, 75, 77, 85, 86, 87, 88, 89, 90, 91, 92, 94, 98, 100, 102, 104, 115, 116, 117, 118, 119:
		return 1
	case 69, 72, 76, 80, 93, 96, 97, 99, 101, 107, 109, 110, 111, 112, 113, 114, 121, 122, 123, 124:
		return 2
	case 73, 95:
		return 3
	case 70, 78, 79:
		return 4
	case 68, 74, 81, 82, 103, 105, 106, 108, 120:
		return -1
	case 83:
		return 0
	}
	return -2
}

// walk6 calls fn for each change of a list. It reports false, having
// called fn for none, where the list is not one: a number that is no
// change to characters, or a change that runs past the end.
func walk6(g []byte, fn func(op byte, arg []byte)) bool {
	for rest := g; len(rest) > 0; {
		n := sprm6Size(rest[0])
		if n == -1 {
			if len(rest) < 2 {
				return false
			}
			n = 1 + int(rest[1])
		}
		if n < 0 || 1+n > len(rest) {
			return false
		}
		rest = rest[1+n:]
	}
	if fn == nil {
		return true
	}
	for len(g) > 0 {
		n := sprm6Size(g[0])
		if n == -1 {
			n = 1 + int(g[1])
		}
		fn(g[0], g[1:1+n])
		g = g[1+n:]
	}
	return true
}

// style6 is what a style says of its characters, and its own changes
// to its paragraphs.
type style6 struct {
	base  int    // the style it is based on, or -1
	chpx  []byte // its changes to its characters
	papx  []byte // a paragraph style's changes to its paragraphs (word6list.go)
	props props6 // what it says of its characters, with the styles it is based on
	done  bool
}

// style6 returns what a style says of its characters, by its own
// changes over the style it is based on.
func (d *Doc6) style6(istd, depth int) props6 {
	if istd < 0 || istd >= len(d.styles) || depth > maxStyleDepth {
		return props6{}
	}
	s := &d.styles[istd]
	if s.done {
		return s.props
	}
	s.done = true // a style based on itself, through others or not, ends here
	base := d.style6(s.base, depth+1)
	p := base
	walk6(s.chpx, func(op byte, arg []byte) { p.apply(op, arg, &base) })
	p.own = 0 // a run in the style sets none of it
	s.props = p
	return p
}

// maxStyleDepth bounds the styles a style is based on, one on another.
const maxStyleDepth = 64

// readStyles6 reads of each style the one it is based on and its
// changes to its characters, and a paragraph style's to its paragraphs
// ([MS-DOC] 2.9.260 describes the later form of the same record; in this
// version a name is bytes after its length).
func (d *Doc6) readStyles6(b []byte) {
	if len(b) < 6 {
		return
	}
	head, count, base := int(le.Uint16(b)), min(int(le.Uint16(b[2:])), maxStyles), int(le.Uint16(b[4:]))
	if head < 4 || 2+head > len(b) || base < 6 {
		return
	}
	b = b[2+head:]
	d.styles = make([]style6, count)
	for i := range d.styles {
		d.styles[i].base = -1
	}
	for i := 0; i < count && len(b) >= 2; i++ {
		size := int(le.Uint16(b))
		b = b[2:]
		if size > len(b) {
			break
		}
		std := b[:size]
		b = b[size:]
		if size < base+1 {
			continue
		}
		s := &d.styles[i]
		kind, upxs := int(std[2]&0xF), int(std[4]&0xF)
		if from := int(le.Uint16(std[2:]) >> 4); from != 0x0FFF && from != i {
			s.base = from
		}
		// After the name, the lists of changes, each after its length
		// and each at an even place: a paragraph style's first is its
		// paragraphs' (after the style's number, in two bytes), its
		// second its characters'; a character style's first is its
		// characters'.
		at := base + 1 + int(std[base]) + 1
		want := 1
		if kind != 1 {
			want = 0
		}
		for k := 0; k < upxs && k <= want; k++ {
			at += at & 1
			if at+2 > size {
				break
			}
			n := int(le.Uint16(std[at:]))
			at += 2
			if at+n > size {
				break
			}
			if k == want && walk6(std[at:at+n], nil) {
				s.chpx = std[at : at+n]
			}
			if k == 0 && kind == 1 && n > 2 {
				s.papx = std[at+2 : at+n]
			}
			at += n
		}
	}
	for i := range d.styles {
		d.style6(i, 0)
	}
}

// chpx6 returns the changes of the run that holds the character at the
// stream offset fc, and the offsets the run covers. ok is false where
// no run does, or where what stands there is not a list of changes.
func (d *Doc6) chpx6(fc int64) (g []byte, from, to int64, ok bool) {
	t := &d.chpBins
	i := sort.Search(len(t.pns), func(i int) bool { return int64(t.fcs[i+1]) > fc })
	if i >= len(t.pns) || int64(t.fcs[i]) > fc {
		return nil, 0, 0, false
	}
	at := int64(t.pns[i]) * 512
	if at+512 > int64(len(d.stream)) {
		return nil, 0, 0, false
	}
	page := d.stream[at : at+512]
	n := int(page[511])
	if n == 0 || 4*(n+1)+n > 511 {
		return nil, 0, 0, false
	}
	j := sort.Search(n, func(j int) bool { return int64(le.Uint32(page[4*j+4:])) > fc })
	if j >= n || int64(le.Uint32(page[4*j:])) > fc {
		return nil, 0, 0, false
	}
	from, to = int64(le.Uint32(page[4*j:])), int64(le.Uint32(page[4*j+4:]))
	// The run's entry: where its changes are in the page, in pairs of
	// bytes; none where it has none. They begin with their length.
	off := 2 * int(page[4*(n+1)+j])
	if off == 0 {
		return nil, from, to, true
	}
	if off+1 > 511 || off+1+int(page[off]) > 511 {
		return nil, from, to, false
	}
	g = page[off+1 : off+1+int(page[off])]
	return g, from, to, walk6(g, nil)
}

// marks6 reports whether the characters' properties must be read: spans
// are asked for, the fonts name more than one code page, or some run or
// style says its text is hidden, removed or a symbol. Most documents
// need none of it, and their characters' properties are then not looked
// at.
func (d *Doc6) marks6() bool {
	if d.opts != nil && d.opts.Spans || d.mixed {
		// Spans are asked for, or text may be in more than one code
		// page, by its font.
		return len(d.chpBins.pns) > 0
	}
	found := false
	see := func(op byte, _ []byte) {
		found = found || op == sprm6Vanish || op == sprm6Removed || op == sprm6Symbol
	}
	for i := range d.styles {
		walk6(d.styles[i].chpx, see)
	}
	for _, pn := range d.chpBins.pns {
		at := int64(pn) * 512
		if found || at+512 > int64(len(d.stream)) {
			continue
		}
		page := d.stream[at : at+512]
		n := int(page[511])
		if 4*(n+1)+n > 511 {
			continue
		}
		for j := 0; j < n; j++ {
			off := 2 * int(page[4*(n+1)+j])
			if off == 0 || off+1 > 511 || off+1+int(page[off]) > 511 {
				continue
			}
			walk6(page[off+1:off+1+int(page[off])], see)
		}
	}
	return found
}

// chars6 is text being gathered, as bytes (each in the code page of its
// run; in a wide file, UTF-8), with the changes each part of it has.
type chars6 struct {
	raw  []byte
	segs []seg6
}

// seg6 is a part of the text with one list of changes and in one link:
// where it begins, the list, and where the link leads.
type seg6 struct {
	at   int
	g    []byte
	href string
}

// put adds a byte that has the changes g and stands in a link to href.
func (c *chars6) put(b byte, g []byte, href string) {
	if n := len(c.segs); n == 0 || !sameList(c.segs[n-1].g, g) || c.segs[n-1].href != href {
		c.segs = append(c.segs, seg6{len(c.raw), g, href})
	}
	c.raw = append(c.raw, b)
}

// sameList reports whether two lists of changes are the same list of
// the file, not two that say the same.
func sameList(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (c *chars6) reset() { c.raw, c.segs = c.raw[:0], c.segs[:0] }

// attrs6 returns what a span says of text with the changes g, in a
// paragraph whose style says style.
func (d *Doc6) attrs6(g []byte, style *props6) attrs {
	p := *style
	walk6(g, func(op byte, arg []byte) {
		if op == sprm6Style {
			// A character style: what it changes, over the paragraph's.
			if istd := int(le.Uint16(arg)); istd < len(d.styles) {
				walk6(d.styles[istd].chpx, func(op byte, arg []byte) { p.apply(op, arg, style) })
			}
			return
		}
		p.apply(op, arg, style)
	})
	return p.attrs(d.opts != nil && d.opts.Spans)
}

// runCP returns the code page of text with the changes g, in a paragraph
// whose style says style: that of its font's character set, the run's
// own font over its character style's and its paragraph style's, or the
// document's where the font names none.
func (d *Doc6) runCP(g []byte, style *props6) int {
	if !d.mixed {
		return d.cp
	}
	p := *style
	walk6(g, func(op byte, arg []byte) {
		if op == sprm6Style {
			if istd := int(le.Uint16(arg)); istd < len(d.styles) {
				walk6(d.styles[istd].chpx, func(op byte, arg []byte) { p.apply(op, arg, style) })
			}
			return
		}
		p.apply(op, arg, style)
	})
	if p.hasFont && int(p.font) < len(d.fontCP) && d.fontCP[p.font] != 0 {
		return d.fontCP[p.font]
	}
	return d.cp
}

// hidden6 reports whether text with the changes g is hidden.
func (d *Doc6) hidden6(g []byte, style *props6) bool {
	return d.attrs6(g, style).display != 0
}

// removed6 reports whether a tracked change removed text with the
// changes g.
func removed6(g []byte) bool {
	removed := false
	walk6(g, func(op byte, arg []byte) {
		if op == sprm6Removed {
			removed = toggle(arg[:1], false)
		}
	})
	return removed
}

// symbol6 gives the character a symbol (sprmCSymbol) stands for: a code
// of a symbol font the library knows, or else the character in the
// document's code page, as Word 97's are read.
func (d *Doc6) symbol6(font uint16, char byte) string {
	if int(font) < len(d.fonts) {
		if f := symbol.ByName(d.fonts[font]); f != symbol.None {
			if r, ok := f.Rune(char); ok {
				return string(r)
			}
			return string(utf8.RuneError)
		}
	}
	text, _ := charset.DecodeCodePage(d.cp, []byte{char})
	return text
}

// text6 makes the text of what was gathered: decoded, cleaned, and with
// spans over what is hidden and, where spans are asked for, over what
// is formatted. Text of which nothing is said is made as it always was,
// in one piece.
func (r *reader6) text6(c *chars6, style *props6) (text string, spans []gofastcore.Span, display gofastcore.Display) {
	d := r.d
	any := len(c.segs) == 0 && len(c.raw) > 0 && style.vanish
	links := d.opts != nil && d.opts.Spans
	for _, s := range c.segs {
		_, _, sym := symbol6(s.g)
		any = any || sym || d.attrs6(s.g, style) != (attrs{}) || links && s.href != ""
	}
	if !any {
		var text string
		if d.mixed && !d.wide && len(c.segs) > 0 {
			// Each part in the code page of its font, parts in the same
			// one together.
			var b strings.Builder
			from, cp := 0, d.runCP(c.segs[0].g, style)
			if c.segs[0].at > 0 {
				cp = d.runCP(nil, style)
			}
			flush := func(to, next int) {
				t, u := charset.DecodeCodePage(cp, c.raw[from:to])
				b.WriteString(t)
				r.undecodable(cp, u)
				from, cp = to, next
			}
			for _, sg := range c.segs {
				if next := d.runCP(sg.g, style); next != cp {
					flush(sg.at, next)
				}
			}
			flush(len(c.raw), cp)
			text = b.String()
		} else {
			var undecoded int
			text, undecoded = d.decode6(c.raw)
			r.undecodable(d.cp, undecoded)
		}
		text, removed := clean.String([]byte(text), clean.Prose)
		r.removed += removed
		return text, nil, 0
	}
	r.bt.Reset()
	r.bt.Flags = clean.Ligatures
	before := r.bt.Removed
	// sym is the symbol a part's characters 0x28 stand for, if any.
	type sym6 struct {
		font uint16
		char byte
		ok   bool
	}
	part := func(from, to int, a attrs, sym sym6, cp int) {
		if from >= to {
			return
		}
		var span blocktext.Span
		if a != (attrs{}) {
			span = r.bt.Open(gofastcore.Span{Style: a.style, Href: a.href, Display: a.display})
		}
		for from < to {
			end := to
			if sym.ok {
				if k := bytes.IndexByte(c.raw[from:to], chSymbol); k >= 0 {
					end = from + k
				}
			}
			text, undecoded := d.decodeCP(cp, c.raw[from:end])
			r.undecodable(cp, undecoded)
			r.bt.AppendString(text, blocktext.Keep)
			if end < to {
				r.bt.AppendString(d.symbol6(sym.font, sym.char), blocktext.Keep)
				end++
			}
			from = end
		}
		if a != (attrs{}) {
			r.bt.Close(span)
		}
	}
	// Parts of which the same is said are decoded together: a character
	// of two bytes is not parted where only other properties change.
	from, was, wasSym, wasCP := 0, attrs{}, sym6{}, d.cp
	for i, s := range c.segs {
		a := d.attrs6(s.g, style)
		cp := d.runCP(s.g, style)
		if links {
			a.href = s.href // a link is a span where spans are asked for, as in Word 97
		}
		var sy sym6
		sy.font, sy.char, sy.ok = symbol6(s.g)
		if i == 0 {
			part(0, s.at, style.attrs(d.opts != nil && d.opts.Spans), sym6{}, d.runCP(nil, style)) // text before the first part: the style's
			from, was, wasSym, wasCP = s.at, a, sy, cp
			continue
		}
		if a != was || sy != wasSym || cp != wasCP {
			part(from, s.at, was, wasSym, wasCP)
			from, was, wasSym, wasCP = s.at, a, sy, cp
		}
	}
	part(from, len(c.raw), was, wasSym, wasCP)
	text, spans, display = r.bt.Finish()
	r.removed += r.bt.Removed - before
	return text, spans, display
}

// decode6 decodes text gathered by story: in the document's code page, or
// in a wide file, where it was gathered as UTF-8, as it is.
func (d *Doc6) decode6(raw []byte) (string, int) {
	return d.decodeCP(d.cp, raw)
}

// decodeCP decodes text gathered by story in the code page cp, or in a
// wide file, where it was gathered as UTF-8, as it is.
func (d *Doc6) decodeCP(cp int, raw []byte) (string, int) {
	if d.wide {
		return string(raw), 0
	}
	return charset.DecodeCodePage(cp, raw)
}
