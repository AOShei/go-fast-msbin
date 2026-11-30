package doc

import (
	"sort"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/blocktext"
	"github.com/AOShei/go-fast-core/charset"
	"github.com/AOShei/go-fast-core/clean"
)

// The character properties of a document of Word 6 or 95. A run of
// characters says how it differs from its paragraph's style in a list
// of changes, each a number of one byte and what it sets; the numbers
// and the sizes are this version's own. Two things are read of them:
// that the text is hidden, and that a tracked change removed it.

// The changes that are read.
const (
	sprm6Removed = 65 // sprmCFStrikeRM: a tracked change removed the text
	sprm6Style   = 80 // sprmCIstd: the character style
	sprm6Plain   = 83 // sprmCPlain: as the paragraph's style has it
	sprm6Vanish  = 92 // sprmCFVanish: hidden text
)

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

// style6 is what a style says of its characters.
type style6 struct {
	base   int    // the style it is based on, or -1
	chpx   []byte // its changes to its characters
	vanish bool   // its text is hidden
	done   bool
}

// vanish6 reports whether a style's text is hidden, by its own changes
// over the style it is based on.
func (d *Doc6) vanish6(istd, depth int) bool {
	if istd < 0 || istd >= len(d.styles) || depth > maxStyleDepth {
		return false
	}
	s := &d.styles[istd]
	if s.done {
		return s.vanish
	}
	s.done = true // a style based on itself, through others or not, ends here
	v := d.vanish6(s.base, depth+1)
	walk6(s.chpx, func(op byte, arg []byte) {
		if op == sprm6Vanish {
			v = toggle(arg[:1], v)
		}
	})
	s.vanish = v
	return v
}

// maxStyleDepth bounds the styles a style is based on, one on another.
const maxStyleDepth = 64

// readStyles6 reads of each style the one it is based on and its
// changes to its characters ([MS-DOC] 2.9.260 describes the later form
// of the same record; in this version a name is bytes after its length).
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
		// and each at an even place: a paragraph style's second is its
		// characters', a character style's first.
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
			at += n
		}
	}
	for i := range d.styles {
		d.vanish6(i, 0)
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

// marks6 reports whether any run or style of the document says its text
// is hidden or removed. Most documents say neither, and their characters'
// properties are then not looked at.
func (d *Doc6) marks6() bool {
	found := false
	see := func(op byte, _ []byte) {
		found = found || op == sprm6Vanish || op == sprm6Removed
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

// chars6 is text being gathered, in the bytes of the document's code
// page, with the changes each part of it has.
type chars6 struct {
	raw  []byte
	segs []seg6
}

// seg6 is a part of the text with one list of changes: where it begins,
// and the list.
type seg6 struct {
	at int
	g  []byte
}

// put adds a byte that has the changes g.
func (c *chars6) put(b byte, g []byte) {
	if n := len(c.segs); n == 0 || !sameList(c.segs[n-1].g, g) {
		c.segs = append(c.segs, seg6{len(c.raw), g})
	}
	c.raw = append(c.raw, b)
}

// sameList reports whether two lists of changes are the same list of
// the file, not two that say the same.
func sameList(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (c *chars6) reset() { c.raw, c.segs = c.raw[:0], c.segs[:0] }

// hidden6 reports whether text with the changes g is hidden, in a
// paragraph whose style says style.
func (d *Doc6) hidden6(g []byte, style bool) bool {
	v := style
	walk6(g, func(op byte, arg []byte) {
		switch op {
		case sprm6Vanish:
			v = toggle(arg[:1], v)
		case sprm6Plain:
			v = style
		case sprm6Style:
			// A character style: what it says of hidden text, over the
			// paragraph's.
			if istd := int(le.Uint16(arg)); istd < len(d.styles) {
				walk6(d.styles[istd].chpx, func(op byte, arg []byte) {
					if op == sprm6Vanish {
						v = toggle(arg[:1], v)
					}
				})
			}
		}
	})
	return v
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

// text6 makes the text of what was gathered: decoded, cleaned, and with
// a span over what is hidden. Text of which nothing is hidden is made as
// it always was, in one piece.
func (r *reader6) text6(c *chars6, style bool) (text string, spans []gofastcore.Span, display gofastcore.Display) {
	d := r.d
	any := style && len(c.segs) == 0 && len(c.raw) > 0
	for _, s := range c.segs {
		any = any || d.hidden6(s.g, style)
	}
	if !any {
		text, undecoded := charset.DecodeCodePage(d.cp, c.raw)
		r.undecoded += undecoded
		text, removed := clean.String([]byte(text), clean.Prose)
		r.removed += removed
		return text, nil, 0
	}
	r.bt.Reset()
	r.bt.Flags = clean.Ligatures
	before := r.bt.Removed
	part := func(from, to int, hidden bool) {
		if from >= to {
			return
		}
		text, undecoded := charset.DecodeCodePage(d.cp, c.raw[from:to])
		r.undecoded += undecoded
		if !hidden {
			r.bt.AppendString(text, blocktext.Keep)
			return
		}
		span := r.bt.Open(gofastcore.Span{Display: gofastcore.DisplayHidden})
		r.bt.AppendString(text, blocktext.Keep)
		r.bt.Close(span)
	}
	// Parts that are hidden alike are decoded together: a character of
	// two bytes is not parted where only other properties change.
	from, was := 0, style
	for i, s := range c.segs {
		h := d.hidden6(s.g, style)
		if i == 0 {
			part(0, s.at, style) // text before the first part: the style's
			from, was = s.at, h
			continue
		}
		if h != was {
			part(from, s.at, was)
			from, was = s.at, h
		}
	}
	part(from, len(c.raw), was)
	text, spans, display = r.bt.Finish()
	r.removed += r.bt.Removed - before
	return text, spans, display
}
