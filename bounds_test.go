package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The fixed bounds of the readers say what they leave out
// (limit.exceeded), as every bound of the library does: here groups of
// shapes nested deeper than the drawing is followed, in the three
// formats, and the places a master keeps for the date, the footer and
// the slide's number.
func TestBoundsSaid(tt *testing.T) {
	said := func(name string, ws []gofastcore.Warning, want string) {
		tt.Helper()
		for _, w := range ws {
			if w.Code == gofastcore.WarnLimitExceeded && strings.HasPrefix(w.Message, want) {
				return
			}
		}
		tt.Errorf("%s: %q not said: %+v", name, want, ws)
	}
	const depth = "groups of shapes nested more than 64 deep were not read"

	// PowerPoint: a group nested 70 deep, its shape's text at the bottom.
	nested := t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, "deep")}.Bytes()
	for i := 0; i < 70; i++ {
		nested = t.ArtContainer(0xF003, t.PPTShape{Group: &[4]int32{0, 0, 10, 10}, Top: 100, Left: 100, Right: 900, Bottom: 300}.Bytes(), nested)
	}
	deck := pptDeck{slides: []pptSlide{{outline: t.PPTText(0, "One"), layout: 1,
		shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(), nested}}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	said("PowerPoint", doc.Parts[0].Warnings, depth)

	// Word: the same depth in the drawing of the main text.
	var group []byte = wordShape(10, false, t.ArtProp{ID: 0x0104, Value: 1})
	for i := 0; i < 70; i++ {
		group = t.ArtContainer(0xF003, wordShape(uint32(100+i), true), group)
	}
	doc = mustExtract(tt, wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "Text."}}, Drawing: wordDrawing(group)}), nil)
	said("Word", doc.Parts[0].Warnings, depth)

	// Excel: a sheet's drawing.
	group = t.ArtShape(10, 1, 1, t.ArtProp{ID: 0x0104, Value: 1})
	for i := 0; i < 70; i++ {
		group = t.ArtContainer(0xF003, group)
	}
	doc = mustExtract(tt, book(nil, t.Sheet{Name: "Data", Records: [][]byte{t.Label(0, 0, xfGeneral, "x"), t.MsoDrawing(t.ArtContainer(0xF002, group))}}), nil)
	said("Excel", doc.Parts[0].Warnings, depth)

	// A master with more places for the date, the footer and the number
	// than are kept: each in a place of its own.
	var places [][]byte
	for i := 0; i < 66; i++ {
		places = append(places, t.PPTShape{Top: int16(4000 + i), Left: 100, Right: 1000, Bottom: 4200, Placeholder: 9, Text: t.PPTText(4, "*", t.PPTField(0x0FFA, 0))}.Bytes())
	}
	deck = pptDeck{master: [][]byte{t.PPTShapes(places...)}, slides: []pptSlide{{outline: t.PPTText(0, "One"), layout: 1,
		shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}}}}
	doc = mustExtract(tt, deck.bytes(), nil)
	said("master", doc.Warnings, "places of a master for the date, the footer and the slide's number past 64 were not read")
}

// A Word document's sections past the bound on their number, and names of
// its comments' authors past it, are not read, and that is said with how
// many, as limit.exceeded; Word 6 and 95 too. The sections before it and
// the names before it are read.
func TestWordSectionsAndAuthorsBound(tt *testing.T) {
	const past = 3
	sections := make([]t.DocSection, 1<<20+past)
	doc := mustExtract(tt, wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "Text."}}, Sections: sections}), nil)
	if w, ok := partWarning(doc.Parts[0], gofastcore.WarnLimitExceeded, "sections past 1048576 were not read"); !ok || !strings.Contains(w.Message, "3 sections") || w.Severity != gofastcore.SeverityError {
		tt.Errorf("sections: %+v", doc.Parts[0].Warnings)
	}

	doc = mustExtract(tt, wordFileOf(t.DocFile{
		Main:        []t.DocPara{{Text: "A claim\x05."}},
		Comments:    []t.DocComment{{Author: "Ada", Text: []t.DocPara{{Text: "\x05 Check this."}}}},
		MoreAuthors: 1<<20 - 1 + past,
	}), nil)
	if w, ok := partWarning(doc.Parts[0], gofastcore.WarnLimitExceeded, "names of comment authors past 1048576 were not read"); !ok || !strings.Contains(w.Message, "3 names") || w.Severity != gofastcore.SeverityError {
		tt.Errorf("authors: %+v", doc.Parts[0].Warnings)
	}
	author := ""
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteComment {
			author = b.Attrs[gofastcore.AttrAuthor]
		}
	}
	if author != "Ada" {
		tt.Errorf("the comment's author: %q", author)
	}

	authors := append([]string{"Ann"}, make([]string, 1<<20-1+past)...)
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: "Body\x05.\r",
		Comments: []t.Word6Comment{{At: 4, Text: "c"}}, Authors: authors}.Stream()}), nil)
	if w, ok := partWarning(doc.Parts[0], gofastcore.WarnLimitExceeded, "names of comment authors past 1048576 were not read"); !ok || !strings.Contains(w.Message, "3 names") {
		tt.Errorf("Word 6 authors: %+v", doc.Parts[0].Warnings)
	}
}
