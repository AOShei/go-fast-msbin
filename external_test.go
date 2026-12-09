package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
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
	if got, want := externalWarning(doc), "1 reference to a file or address outside the document; nothing was fetched"; got != want {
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
	if got, want := externalWarning(doc), "2 references to files or addresses outside the document; nothing was fetched"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	// With the first slide only, the master's picture and the slide's.
	doc = mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Parts: gofastcore.PartRange{First: 1, Last: 1}})
	if got, want := externalWarning(doc), "2 references to files or addresses outside the document; nothing was fetched"; got != want {
		tt.Errorf("the first slide: got %q, want %q", got, want)
	}
	// With the second slide only, the master's picture: its notes
	// page's is not counted.
	doc = mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2, Last: 2}})
	if got, want := externalWarning(doc), "1 reference to a file or address outside the document; nothing was fetched"; got != want {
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
	if got, want := externalWarning(doc), "4 references to files or addresses outside the document; nothing was fetched"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != "1 DDE field, which asks another program for data; none of it is run" {
		tt.Errorf("active content: %+v", doc.Warnings)
	}
}

// A .doc file stores each field's type as a number where the field
// begins (Plcfld, [MS-DOC] 2.9.90 flt), whatever language the
// instruction is written in: Word in French writes INCLUREIMAGE for
// INCLUDEPICTURE. The number decides where it is a known type; where it
// is not, or the file has no field table, the first word does. Nested
// fields and the fields of footnotes are counted, and a linked picture
// in the result of an INCLUDEPICTURE field, known by its number, is
// counted once with the field.
func TestWordFieldTypeNumbers(tt *testing.T) {
	spec := t.Sprm(0x0855, 1)
	withShape := func(text string) t.DocPara {
		at := strings.IndexByte(text, 0x08)
		return t.DocPara{Text: text, Runs: []t.DocRun{{Len: at}, {Len: 1, Chpx: spec}, {Len: len(text) - at - 1}}}
	}
	main := []t.DocPara{
		withShape("\x13 INCLUREIMAGE \"http://example.com/a.jpg\" \\d \x14\x08\x15"),
		{Text: "\x13 INCLUDEPICTURE \"b.jpg\" \x14\x15"},
		{Text: "\x13 INCLUDETEXT \"c.doc\" \x14c\x15"},
		{Text: "\x13 PAGE \x141\x15"},
		{Text: "\x13 INCLUDETEXT \"d.doc\" \x14d\x15"},
		{Text: "\x13 SI 1 = 1 \"\x13 INCLUREIMAGE \"e.png\" \x14\x15\" \x14\x15"},
		{Text: "\x13 DDEAUTOMATIQUE Excel \"f.xls\" \x14\x15"},
		{Text: "See\x02."},
	}
	types := []byte{
		0x43,       // INCLUDEPICTURE
		0x43,       // INCLUDEPICTURE
		0x01,       // not a known type: the word decides
		0x21,       // PAGE
		0x21,       // PAGE: the number decides over the word
		0x07, 0x43, // IF, and INCLUDEPICTURE inside it
		0x2E, // DDEAUTO
	}
	footnotes := [][]t.DocPara{{{Text: "\x02 \x13 INCLUREIMAGE \"g.png\" \x14\x15"}}}
	shape := strings.IndexByte(main[0].Text, 0x08)
	file := func(typed bool) *gofastcore.Document {
		d := t.DocFile{
			Main: main, Footnotes: footnotes,
			Drawing: wordDrawing(wordShape(10, false, linkedPicture("http://example.com/a.jpg", true)...)),
			Anchors: []t.DocAnchor{{CP: shape, Shape: 10}},
		}
		if typed {
			d.FieldTypes, d.FtnFieldTypes = types, []byte{0x43}
		}
		return mustExtract(tt, wordFileOf(d), nil)
	}
	doc := file(true)
	if got, want := externalWarning(doc), "5 references to files or addresses outside the document; nothing was fetched"; got != want {
		tt.Errorf("by number: got %q, want %q", got, want)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != "1 DDE field, which asks another program for data; none of it is run" {
		tt.Errorf("by number, active content: %+v", doc.Warnings)
	}
	// Without the field tables, the words: the French ones are not
	// known, and the linked picture is counted for itself.
	doc = file(false)
	if got, want := externalWarning(doc), "4 references to files or addresses outside the document; nothing was fetched"; got != want {
		tt.Errorf("by word: got %q, want %q", got, want)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); ok {
		tt.Errorf("by word, active content: %+v", doc.Warnings)
	}
}

// A MACROBUTTON field runs a macro when clicked, and a HYPERLINK field
// whose address is javascript: or vbscript: runs a script when followed:
// both are active content, a field that runs a macro (as go-fast-ooxml
// and go-fast-rtf count it and as go-fast-odf counts a text:execute-macro
// field) and an address that runs a script (as go-fast-html counts such
// a link), said with the document's DDE fields. A field's type number
// (0x33 MACROBUTTON, 0x58 HYPERLINK) decides where the file has one, as
// for the other fields; else the first word. A GOTOBUTTON field (0x32)
// only jumps inside the document, and a link to a place in it or to a
// web address runs nothing. Word 6/95 documents count them by the word.
func TestWordMacroButtonAndScriptLink(tt *testing.T) {
	// A CONTROL field (0x57) stands for an ActiveX control, counted as
	// go-fast-rtf counts \objocx; a PRINT field (0x30) sends code to the
	// printer.
	main := []t.DocPara{
		{Text: "\x13 MACROBUTTON Envoyer Cliquez ici \x15"},
		{Text: "\x13 BOUTONMACRO Envoyer Cliquez ici \x15"},
		{Text: "\x13 GOTOBUTTON Fin Aller \x15"},
		{Text: "\x13 DDE Excel \"f.xls\" \x14\x15"},
		{Text: "\x13 HYPERLINK \"javascript:alert(1)\" \x14Click\x15"},
		{Text: "\x13 HYPERLINK \\l \"javascript\" \x14Place\x15"},
		{Text: "\x13 HYPERLINK \"https://example.org/\" \x14Web\x15"},
		{Text: "\x13 PAGE \x141\x15"},
		{Text: "\x13 CONTROL Forms.CommandButton.1 \\s \x14\x15"},
		{Text: "\x13 PRINT \\p page \"0 0 moveto\" \x15"},
	}
	file := func(types []byte) *gofastcore.Document {
		return mustExtract(tt, wordFileOf(t.DocFile{Main: main, FieldTypes: types}), nil)
	}
	for _, c := range []struct {
		name  string
		types []byte
		want  string
	}{
		{"by number", []byte{0x33, 0x33, 0x32, 0x2D, 0x58, 0x58, 0x58, 0x21, 0x57, 0x30},
			"2 fields that run a macro, 1 ActiveX control, 1 DDE field, which asks another program for data, 1 address that runs a script (javascript:, vbscript:), 1 field that sends code to the printer; none of it is run"},
		// The number decides over the word: PAGE's number on a
		// MACROBUTTON field and on a HYPERLINK field.
		{"number over word", []byte{0x21, 0x33, 0x32, 0x2D, 0x21, 0x58, 0x58, 0x21, 0x21, 0x21},
			"1 DDE field, which asks another program for data, 1 field that runs a macro; none of it is run"},
		{"by word", nil,
			"1 ActiveX control, 1 DDE field, which asks another program for data, 1 address that runs a script (javascript:, vbscript:), 1 field that runs a macro, 1 field that sends code to the printer; none of it is run"},
	} {
		doc := file(c.types)
		if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != c.want {
			tt.Errorf("%s: active content: %+v", c.name, doc.Warnings)
		}
	}

	// The script is the link's address.
	doc := mustExtract(tt, wordFileOf(t.DocFile{Main: main}), &gofastcore.Options{Spans: true})
	hrefs := 0
	for _, b := range doc.Parts[0].Blocks {
		for _, s := range b.Spans {
			if s.Href == "javascript:alert(1)" && b.Text[s.Start:s.End] == "Click" {
				hrefs++
			}
		}
	}
	if hrefs != 1 {
		tt.Errorf("the javascript: address is not the link's: %+v", doc.Parts[0].Blocks)
	}

	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409,
		Text: "a \x13 MACROBUTTON Save Save\x15 \x13 HYPERLINK \"vbscript:MsgBox(1)\" \x14b\x15.\r"}.Stream()}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok ||
		w.Message != "1 address that runs a script (javascript:, vbscript:), 1 field that runs a macro; none of it is run" {
		tt.Errorf("Word 6: %+v", doc.Warnings)
	}
	found := false
	for _, b := range doc.Parts[0].Blocks {
		found = found || b.Kind == gofastcore.KindNote && b.Text == "MACROBUTTON Save Save"
	}
	if !found {
		tt.Errorf("Word 6: no note with the field's code: %+v", doc.Parts[0].Blocks)
	}
}

// A DATABASE field (the result of a query of a database) and an RD field
// (a file a table of contents or an index takes in) refer outside the
// document, as an INCLUDETEXT field does. go-fast-core's KnownNumber
// lists no type number for them, so the first word says it, with the
// number "not a known type" (0x01) or none.
func TestWordDatabaseAndRDFields(tt *testing.T) {
	main := []t.DocPara{
		{Text: "\x13 DATABASE \\d \"C:\\\\data\\\\orders.mdb\" \\s \"SELECT * FROM Orders\" \x14result\x15"},
		{Text: "\x13 RD \"chapter2.doc\" \\f \x14\x15"},
		{Text: "\x13 PAGE \x141\x15"},
	}
	for _, types := range [][]byte{nil, {0x01, 0x01, 0x21}} {
		doc := mustExtract(tt, wordFileOf(t.DocFile{Main: main, FieldTypes: types}), nil)
		if got, want := externalWarning(doc), "2 references to files or addresses outside the document; nothing was fetched"; got != want {
			tt.Errorf("types %x: got %q, want %q", types, got, want)
		}
	}
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409,
		Text: "a \x13 DATABASE \\d \"a.mdb\" \x14b\x15.\r"}.Stream()}), nil)
	if got, want := externalWarning(doc), "1 reference to a file or address outside the document; nothing was fetched"; got != want {
		tt.Errorf("Word 6: got %q, want %q", got, want)
	}
}
