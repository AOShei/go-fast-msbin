package doc

import (
	"sort"

	"github.com/AOShei/go-fast-core/charset"
	"github.com/AOShei/go-fast-core/label"
	"github.com/AOShei/go-fast-core/symbol"
)

// The lists of a document of Word 6 or 95. A paragraph of a list says
// which kind of list it is in (sprmPNLvlAnm) and how its label is made
// (sprmPAnld, [the autonumber descriptor]): for a bullet, the character
// itself and its font; for a number, only its format, the text around
// it and where it starts. The number is counted by Word when it lays
// the page out, and is not in the file.
//
// Bullets are read. Numbers are not: a numbered paragraph is given with
// its text and without its number, since a number counted otherwise
// than Word counts it would be a wrong one.

// The changes to a paragraph's properties that are read.
const (
	sprm6Anld    = 12 // sprmPAnld: how the label is made
	sprm6ListLvl = 13 // sprmPNLvlAnm: the kind of list
)

// The kinds of list a paragraph says it is in: 1 to 9 are the levels of
// outline numbering, 10 a numbered list, 11 a list of bullets, and 12 a
// paragraph of a list that has no label of its own.
const lvl6Bullets = 11

// What the label is made of (the autonumber descriptor, 52 bytes).
const (
	anldNfc    = 0  // the format of the number; 255 for none: a bullet
	anldBefore = 1  // the characters of text before the number
	anldFont   = 6  // the font of the label, or a number past the fonts for the paragraph's
	anldText   = 20 // the text before and after the number
	anldSize   = 52
	nfcBullet  = 255
)

// pap6Size returns the size of what a change to a paragraph's properties
// sets: -1 where a byte gives its length, -2 for a number that is not
// known here, at which the reading of a list of changes ends.
func pap6Size(op byte) int {
	switch op {
	case 4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 24, 25, 29, 37, 44, 50, 51:
		return 1
	case 2, 16, 17, 18, 19, 20, 21, 22, 26, 27, 28, 30, 31, 32, 33, 34, 35, 36, 38, 39, 40, 41, 42, 43, 45, 46, 47, 48, 49:
		return 2
	case 3, 12, 15, 52:
		return -1
	}
	return -2
}

// sprm6Ttp is sprmPFTtp: the paragraph mark ends a row of a table.
const sprm6Ttp = 25

// cellText6 returns the text the paragraph whose mark is at the stream
// offset fc gives a table cell: a paragraph of a list of bullets keeps
// its bullet in front of its text, as a Word 97 cell's list items keep
// their labels, and the bullet alone where the paragraph has no text.
// The mark that ends a row has none. In a note, as in the body there,
// no bullet is given.
func (d *Doc6) cellText6(fc int64, text string, inNote bool) string {
	if inNote {
		return text
	}
	g := d.papx6(fc)
	if ttp6(g) {
		return text
	}
	mark, ok := d.bullet6(g)
	switch {
	case !ok:
		return text
	case text == "":
		return mark
	}
	return mark + " " + text
}

// ttp6 reports whether the changes g say the paragraph mark ends a row.
func ttp6(g []byte) bool {
	ttp := false
	for len(g) > 0 {
		n := pap6Size(g[0])
		if n == -1 {
			if len(g) < 2 {
				break
			}
			n = 1 + int(g[1])
		}
		if n < 0 || 1+n > len(g) {
			break
		}
		if g[0] == sprm6Ttp {
			ttp = g[1] != 0
		}
		g = g[1+n:]
	}
	return ttp
}

// papx6 returns the changes to the properties of the paragraph whose
// last character is at the stream offset fc, or nil.
func (d *Doc6) papx6(fc int64) []byte {
	t := &d.bins
	i := sort.Search(len(t.pns), func(i int) bool { return int64(t.fcs[i+1]) > fc })
	if i >= len(t.pns) || int64(t.fcs[i]) > fc {
		return nil
	}
	at := int64(t.pns[i]) * 512
	if at+512 > int64(len(d.stream)) {
		return nil
	}
	page := d.stream[at : at+512]
	n := int(page[511])
	if n == 0 || 4*(n+1)+7*n > 511 {
		return nil
	}
	j := sort.Search(n, func(j int) bool { return int64(le.Uint32(page[4*j+4:])) > fc })
	if j >= n || int64(le.Uint32(page[4*j:])) > fc {
		return nil
	}
	// The run's entry: where its properties are in the page, in pairs of
	// bytes. They begin with their length in pairs and the style, in two
	// bytes; the changes follow.
	off := 2 * int(page[4*(n+1)+7*j])
	if off == 0 || off+3 > 511 {
		return nil
	}
	end := off + 1 + 2*int(page[off])
	if end > 512 || end < off+3 {
		return nil
	}
	return page[off+3 : end]
}

// bullet6 returns the bullet of a paragraph with the changes g: the
// character a reader sees. ok is false for a paragraph that is not one
// of a list of bullets.
func (d *Doc6) bullet6(g []byte) (mark string, ok bool) {
	kind, anld := byte(0), []byte(nil)
	for len(g) > 0 {
		n := pap6Size(g[0])
		if n == -1 {
			if len(g) < 2 {
				break
			}
			n = 1 + int(g[1])
		}
		if n < 0 || 1+n > len(g) {
			break // the end, or a change that is not known here
		}
		switch g[0] {
		case sprm6ListLvl:
			kind = g[1]
		case sprm6Anld:
			anld = g[2 : 1+n]
		}
		g = g[1+n:]
	}
	if kind != lvl6Bullets || len(anld) < anldSize || anld[anldNfc] != nfcBullet || anld[anldBefore] == 0 {
		return "", false
	}
	// The bullet is the first character of the label's text, a byte in
	// the label's font: a code of a symbol font, or a character of the
	// document's code page.
	c := anld[anldText]
	font := ""
	if ftc := int(le.Uint16(anld[anldFont:])); ftc < len(d.fonts) {
		font = d.fonts[ftc]
	}
	if symbol.ByName(font) != symbol.None {
		return label.Bullet(string(rune(c)), font), true
	}
	text, _ := charset.DecodeCodePage(d.cp, []byte{c})
	return label.Bullet(text, font), true
}
