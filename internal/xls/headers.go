package xls

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-msbin/internal/warn"
)

// A sheet's page headers and footers are what it prints at the top and
// the bottom of each page: the Header and Footer records ([MS-XLS]
// 2.4.136, 2.4.124) for every page, or for the odd pages and the pages
// after the first where the HeaderFooter record (2.4.137, Excel 2007 and
// later) says those differ, and that record's texts for the even pages
// and the first. They are header and footer blocks of the sheet's part,
// the headers before its cells and the footers after, as go-fast-ooxml
// gives a .xlsx sheet's headerFooter, which the renderers leave out
// unless asked for. Those of a custom view (between UserSViewBegin and
// UserSViewEnd, or with the view's identifier) are not the sheet's own.

const (
	recHeader         = 0x0014
	recFooter         = 0x0015
	recUserSViewBegin = 0x01AA
	recUserSViewEnd   = 0x01AB
	recHeaderFooter   = 0x089C
)

// The places of a sheet's page texts, in the order they are given: the
// headers, then the footers, each for every page (or the odd ones), the
// even pages and the first page, as go-fast-ooxml gives oddHeader,
// evenHeader and firstHeader.
const (
	pageHeaderOdd = iota
	pageHeaderEven
	pageHeaderFirst
	pageFooterOdd
	pageFooterEven
	pageFooterFirst
	pageTexts
)

// pageText is a header or footer of a sheet.
type pageText struct {
	text string
	set  bool
	// hidden says the sheet does not use it: an even page's where odd
	// and even pages do not differ, a first page's where the first does
	// not differ.
	hidden bool
}

// headerFooter reads a Header or Footer record: a string, none where
// the record is empty. Excel 5 and 95 write its length in a byte.
func (sh *sheet) headerFooter(at int, b []byte) {
	if sh.inView || sh.pages[at].set {
		return
	}
	sh.pages[at].set = true
	if len(b) == 0 {
		return
	}
	c := &sh.c
	c.b = b
	var raw []byte
	if sh.b.biff5 {
		raw, _ = c.shortStr(reuse(sh.raw))
	} else {
		raw, _ = c.str(reuse(sh.raw))
	}
	sh.raw = raw
	sh.pages[at].text = sh.pageText(raw)
}

// headerFooterPages reads a HeaderFooter record: whether the even pages
// and the first page have their own header and footer, and their texts,
// each a string present only where its count is not zero.
func (sh *sheet) headerFooterPages(b []byte) {
	if sh.inView || sh.sawPages || len(b) < 38 {
		return
	}
	for _, x := range b[12:28] {
		if x != 0 {
			return // a custom view's
		}
	}
	sh.sawPages = true
	flags := le.Uint16(b[28:])
	diffOddEven, diffFirst := flags&0x0001 != 0, flags&0x0002 != 0
	c := &sh.c
	c.b = b[38:]
	for i, at := range [4]int{pageHeaderEven, pageFooterEven, pageHeaderFirst, pageFooterFirst} {
		if le.Uint16(b[30+2*i:]) == 0 {
			continue
		}
		raw, ok := c.str(reuse(sh.raw))
		sh.raw = raw
		if !ok {
			return
		}
		p := &sh.pages[at]
		p.set, p.text = true, sh.pageText(raw)
		if at == pageHeaderEven || at == pageFooterEven {
			p.hidden = !diffOddEven
		} else {
			p.hidden = !diffFirst
		}
	}
}

// pageText makes a header's or a footer's text from its code.
func (sh *sheet) pageText(raw []byte) string {
	text, removed := clean.String([]byte(headerText(string(raw))), clean.Prose)
	sh.removed += removed
	return text
}

// pageBlocks returns the sheet's headers or its footers as blocks, each
// taken from the text the workbook may hold.
func (sh *sheet) pageBlocks(kind gofastcore.Kind) []gofastcore.Block {
	from := pageHeaderOdd
	if kind == gofastcore.KindFooter {
		from = pageFooterOdd
	}
	var out []gofastcore.Block
	for _, p := range sh.pages[from : from+3] {
		if p.text == "" {
			continue
		}
		if !sh.room.Take(gofastcore.BlockCost + len(p.text)) {
			if sh.g.Cut == "" {
				sh.g.Cut = warn.TextLimit
			}
			break
		}
		b := gofastcore.Block{Kind: kind, Text: p.text}
		if p.hidden {
			b.SetDisplayWhole(gofastcore.DisplayHidden)
		}
		out = append(out, b)
	}
	return out
}

// headerText reads the code of a sheet's header or footer ([MS-XLS]
// 2.4.136), as go-fast-ooxml reads a .xlsx sheet's: its left, centre and
// right sections (&L, &C, &R; text before any is the centre's) given in
// that order, a tab between two, with the fields Excel fills in as its
// own dialog names them (&P "&[Page]", &N "&[Pages]", &D "&[Date]", &T
// "&[Time]", &F "&[File]", &A "&[Tab]", &Z "&[Path]", &G "&[Picture]"),
// "&&" a single "&", and what sets how the text looks (fonts, sizes,
// colours, bold and the like) left out.
func headerText(code string) string {
	var sections [3]strings.Builder
	cur := 1
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c != '&' || i+1 == len(code) {
			sections[cur].WriteByte(c)
			continue
		}
		i++
		switch d := code[i]; {
		case d == '&':
			sections[cur].WriteByte('&')
		case d == 'L':
			cur = 0
		case d == 'C':
			cur = 1
		case d == 'R':
			cur = 2
		case d == '"':
			// A font: &"name,style".
			if j := strings.IndexByte(code[i+1:], '"'); j >= 0 {
				i += j + 1
			} else {
				i = len(code)
			}
		case d >= '0' && d <= '9':
			// A size in points.
			for i+1 < len(code) && code[i+1] >= '0' && code[i+1] <= '9' {
				i++
			}
		case d == 'K':
			// A colour: six hexadecimal digits, or a theme colour and
			// a tint (01+050).
			i += min(6, len(code)-i-1)
		default:
			if f, ok := headerFields[d]; ok {
				sections[cur].WriteString(f)
			}
			// Anything else sets how the text looks: bold (&B), italic
			// (&I), underlined (&U, &E), struck (&S), raised (&X),
			// lowered (&Y), outlined (&O), shadowed (&H).
		}
	}
	var parts []string
	for i := range sections {
		if t := strings.TrimSpace(sections[i].String()); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\t")
}

// headerFields are the fields of a header's code, as Excel's dialog
// writes them.
var headerFields = map[byte]string{
	'P': "&[Page]", 'N': "&[Pages]", 'D': "&[Date]", 'T': "&[Time]",
	'F': "&[File]", 'A': "&[Tab]", 'Z': "&[Path]", 'G': "&[Picture]",
}
