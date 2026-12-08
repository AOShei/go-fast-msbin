package gofastmsbin_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// prm0 is the property modifier of a piece that holds a single change
// itself ([MS-DOC] 2.9.215): the change's number and its operand.
func prm0(isprm, val byte) uint16 {
	return uint16(isprm&0x7F)<<1 | uint16(val)<<8
}

// A piece of a file saved fast can change the properties of all its text
// with a single change of its own (a Prm0): hide it, mark it deleted,
// make it italic, or change its paragraph. Each is read as the same
// change in the text's own properties is.
func TestWordPieceSingleChange(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	// Three pieces: the text before, the piece with the change, and the
	// text after.
	middle := func(from, to int, prm uint16) []t.DocPiece {
		return []t.DocPiece{{CP: 0}, {CP: from, Prm: prm}, {CP: to}}
	}
	for _, c := range []struct {
		name   string
		text   []string
		pieces []t.DocPiece
		check  func(tt *testing.T, part *gofastcore.Part, spans bool)
	}{
		{"hidden", []string{"Kept gone kept."}, middle(5, 10, prm0(0x5C, 1)), // sprmCFVanish
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				b := part.Blocks[0]
				if want := []gofastcore.Span{{Start: 5, End: 10, Display: h}}; b.Text != "Kept gone kept." || !reflect.DeepEqual(b.Spans, want) || b.Display != h || b.DisplayedText(h) != "Kept kept." {
					tt.Errorf("%q: spans %+v, display %v", b.Text, b.Spans, b.Display)
				}
			}},
		{"special hidden", []string{"Kept gone kept."}, middle(5, 10, prm0(0x51, 1)), // sprmCFSpecVanish
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				if b := part.Blocks[0]; b.Display != h || b.DisplayedText(h) != "Kept kept." {
					tt.Errorf("%q: spans %+v, display %v", b.Text, b.Spans, b.Display)
				}
			}},
		{"hidden with its mark", []string{"All of it hidden.", "Shown."}, middle(0, 18, prm0(0x5C, 1)),
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				if b := part.Blocks; len(b) != 2 || b[0].DisplayWhole() != h || b[1].Display != 0 {
					tt.Errorf("%+v", b)
				}
			}},
		{"deleted", []string{"Kept removed kept."}, middle(5, 13, prm0(0x41, 1)), // sprmCFRMarkDel
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				if got, want := lines(part), []string{"paragraph Kept kept.", "note:deletion removed"}; !reflect.DeepEqual(got, want) {
					tt.Errorf("%q, want %q", got, want)
				}
				if _, ok := warning(part.Warnings, gofastcore.WarnTextTrackedChanges); !ok {
					tt.Errorf("no tracked changes: %+v", part.Warnings)
				}
			}},
		{"italic", []string{"Plain italic plain."}, middle(6, 12, prm0(0x56, 1)), // sprmCFItalic
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				var want []gofastcore.Span
				if spans {
					want = []gofastcore.Span{{Start: 6, End: 12, Style: gofastcore.StyleItalic}}
				}
				if b := part.Blocks[0]; !reflect.DeepEqual(b.Spans, want) || b.Display != 0 {
					tt.Errorf("spans %+v, want %+v", b.Spans, want)
				}
			}},
		{"paragraph", []string{"Before.", "A heading by its piece.", "After."}, middle(8, 32, prm0(0x78, 1)), // sprmPOutLvl: level 2
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				if got, want := lines(part), []string{"paragraph Before.", "heading2 A heading by its piece.", "paragraph After."}; !reflect.DeepEqual(got, want) {
					tt.Errorf("%q, want %q", got, want)
				}
			}},
		{"none", []string{"Nothing at all."}, middle(0, 8, prm0(0, 0)),
			func(tt *testing.T, part *gofastcore.Part, spans bool) {
				if b := part.Blocks; len(b) != 1 || b[0].Text != "Nothing at all." || len(b[0].Spans) != 0 || b[0].Display != 0 {
					tt.Errorf("%+v", b)
				}
			}},
	} {
		tt.Run(c.name, func(tt *testing.T) {
			var paras []t.DocPara
			for _, s := range c.text {
				paras = append(paras, t.DocPara{Text: s})
			}
			for _, narrow := range []bool{false, true} {
				data := wordFileOf(t.DocFile{Narrow: narrow, Main: paras, Pieces: c.pieces})
				for _, spans := range []bool{false, true} {
					tt.Run(strings.Join([]string{map[bool]string{false: "wide", true: "narrow"}[narrow], map[bool]string{false: "plain", true: "spans"}[spans]}, "/"), func(tt *testing.T) {
						c.check(tt, &mustExtract(tt, data, &gofastcore.Options{Spans: spans}).Parts[0], spans)
					})
				}
			}
		})
	}
}

// A piece that names a list of changes (a Prm1) is given them, as before.
func TestWordPieceListOfChanges(tt *testing.T) {
	data := wordFileOf(t.DocFile{
		Main:   []t.DocPara{{Text: "Plain bold plain."}, {Text: "A heading."}},
		Prcs:   [][]byte{t.Sprm(0x0835, 1), t.Sprm(0x2640, 0)},
		Pieces: []t.DocPiece{{CP: 0}, {CP: 6, Prm: 0<<1 | 1}, {CP: 10}, {CP: 18, Prm: 1<<1 | 1}},
	})
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks
	if got, want := lines(&doc.Parts[0]), []string{"paragraph Plain bold plain.", "heading1 A heading."}; !reflect.DeepEqual(got, want) {
		tt.Fatalf("%q, want %q", got, want)
	}
	if want := []gofastcore.Span{{Start: 6, End: 10, Style: gofastcore.StyleBold}}; !reflect.DeepEqual(b[0].Spans, want) {
		tt.Errorf("spans %+v, want %+v", b[0].Spans, want)
	}
}
