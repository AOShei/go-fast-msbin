package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/cfb/cfbtest"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
)

// The properties of a picture linked to a file or an address: pibName
// and pibFlags ([MS-ODRAW] 2.3.23.7, 2.3.23.9, 2.4.8). A picture that
// only keeps the name of the file it was inserted from has the name and
// no flags.
func linkedPicture(name string, url bool) []t.ArtProp {
	flags := uint32(0x9) // msoblipflagFile, msoblipflagLinkToFile
	if url {
		flags = 0xE // msoblipflagURL, msoblipflagDoNotSave, msoblipflagLinkToFile
	}
	return []t.ArtProp{{ID: 0x0105, Text: name}, {ID: 0x0106, Value: flags}}
}

// externalWarning returns the message of the document's
// input.external_reference warning, or "" for none.
func externalWarning(doc *gofastcore.Document) string {
	w, _ := warning(doc.Warnings, gofastcore.WarnInputExternalReference)
	return w.Message
}

// A picture of a sheet linked to a file outside the workbook is counted
// as a link; one that only names the file it came from is not.
func TestWorkbookLinkedPicture(tt *testing.T) {
	links := [][]byte{t.DrawingGroup(t.PNG(3, 2))}
	sheet := [][]byte{
		t.Label(0, 0, xfGeneral, "x"),
		t.MsoDrawing(t.ArtShape(1, 2, 2, append(linkedPicture(`C:\pictures\logo.png`, false), t.ArtProp{ID: 0x0104, Value: 1})...)), t.Obj(8, 1),
		t.MsoDrawing(t.ArtShape(2, 4, 2, t.ArtProp{ID: 0x0104, Value: 1}, t.ArtProp{ID: 0x0105, Text: "logo.png"})), t.Obj(8, 2),
	}
	doc := mustExtract(tt, book(links, t.Sheet{Name: "Data", Records: sheet}), nil)
	if got, want := externalWarning(doc), "1 link to a file outside the document; nothing was fetched"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	for _, b := range doc.Parts[0].Blocks {
		if strings.Contains(b.Text, "pictures") {
			tt.Errorf("the place of the linked file is given: %+v", b)
		}
	}
}

// A picture of a slide or of a master linked to a file outside the
// presentation is counted as a link, once however many slides show the
// master's. Speaker's notes are text: a picture a notes page links to is
// not counted.
func TestPresentationLinkedPictures(tt *testing.T) {
	group, pictures := t.PPTPictures(t.PNG(4, 3))
	picture := func(props ...t.ArtProp) []byte {
		return t.PPTShape{Top: 150, Left: 5000, Right: 5600, Bottom: 450, Props: append(props, t.ArtProp{ID: 0x0104, Value: 1})}.Bytes()
	}
	deck := pptDeck{
		doc:    [][]byte{group},
		master: [][]byte{t.PPTShapes(picture(linkedPicture("http://example.com/logo.png", true)...))},
		slides: []pptSlide{
			{outline: t.PPTText(6, "One"), shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 15, OutlineRef: 1}.Bytes(),
				picture(linkedPicture(`C:\pictures\chart.png`, false)...),
			}},
			{outline: t.PPTText(0, "Two"), shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
				picture(t.ArtProp{ID: 0x0105, Text: "chart.png"}),
			}, notes: t.PPTShapes(picture(linkedPicture(`C:\pictures\notes.png`, false)...))},
		},
	}
	streams := deck.file().Streams()
	streams["Pictures"] = pictures
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	if got, want := externalWarning(doc), "2 links to files outside the document; nothing was fetched"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	// With the first slide only, the master's picture and the slide's.
	doc = mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Parts: gofastcore.PartRange{First: 1, Last: 1}})
	if got, want := externalWarning(doc), "2 links to files outside the document; nothing was fetched"; got != want {
		tt.Errorf("the first slide: got %q, want %q", got, want)
	}
	// With the second slide only, the master's picture: its notes
	// page's is not counted.
	doc = mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2, Last: 2}})
	if got, want := externalWarning(doc), "1 link to a file outside the document; nothing was fetched"; got != want {
		tt.Errorf("the second slide: got %q, want %q", got, want)
	}
}

// In a Word document the fields that bring in a file (INCLUDEPICTURE,
// INCLUDETEXT, INCLUDE, LINK, IMPORT) and the shapes whose pictures are
// linked to a file are links to files outside; a DDE field asks another
// program for data, and is active content. A linked picture that is the
// result of an INCLUDEPICTURE field is counted once, with the field.
func TestWordExternalFields(tt *testing.T) {
	spec := t.Sprm(0x0855, 1)
	// A paragraph whose one character 0x08 (a shape drawn over the page)
	// is special.
	withShape := func(text string) t.DocPara {
		at := strings.IndexByte(text, 0x08)
		return t.DocPara{Text: text, Runs: []t.DocRun{{Len: at}, {Len: 1, Chpx: spec}, {Len: len(text) - at - 1}}}
	}
	main := []t.DocPara{
		withShape("\x13 INCLUDEPICTURE \"http://example.com/a.png\" \\d \x14\x08\x15"),
		{Text: "\x13 LINK Excel.Sheet.8 \"C:\\\\book.xls\" \"Sheet1!R1C1\" \\a \\p \x14result\x15"},
		{Text: "\x13 DDEAUTO Excel \"C:\\\\book.xls\" \"R1C1\" \x1442\x15"},
		withShape("A picture \x08 linked."),
		withShape("A picture \x08 named."),
		{Text: "\x13 includetext \"C:\\\\part.doc\" \x14Included.\x15"},
	}
	// Where the paragraphs' shapes are: each paragraph is followed by its
	// mark.
	var anchors []t.DocAnchor
	cp := 0
	for i, p := range main {
		if at := strings.IndexByte(p.Text, 0x08); at >= 0 {
			anchors = append(anchors, t.DocAnchor{CP: cp + at, Shape: uint32(10 + i)})
		}
		cp += len(p.Text) + 1
	}
	data := wordFileOf(t.DocFile{
		Main: main,
		Drawing: wordDrawing(
			wordShape(10, false, linkedPicture("http://example.com/a.png", true)...),
			wordShape(13, false, linkedPicture(`C:\pictures\b.png`, false)...),
			wordShape(14, false, t.ArtProp{ID: 0x0105, Text: "c.png"}),
		),
		Anchors: anchors,
	})
	doc := mustExtract(tt, data, nil)
	if got, want := externalWarning(doc), "4 links to files outside the document; nothing was fetched"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != "1 DDE field, which asks another program for data; none was run" {
		tt.Errorf("active content: %+v", doc.Warnings)
	}
}
