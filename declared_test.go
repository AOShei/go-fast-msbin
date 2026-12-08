package gofastmsbin_test

import (
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// What a file declares hidden is declared wherever the text ends up: in
// the cell of a table, in a line of a header, in a note of removed text,
// in a table made of a group's shapes.

const hiddenShape = 0x00020002 // the group's booleans: fHidden, and that it is said

// wordRow is the paragraph that ends a row of a Word table, with the
// row's definition: the edges of its cells and each cell's flags.
func wordRow(flags []uint16, edges ...uint16) []byte {
	body := t.Cat([]byte{byte(len(edges) - 1)}, t.U16(edges...))
	for i := 0; i < len(edges)-1; i++ {
		cell := make([]byte, 20)
		if i < len(flags) {
			cell[0], cell[1] = byte(flags[i]), byte(flags[i]>>8)
		}
		body = append(body, cell...)
	}
	return t.Cat(t.Sprm(0x2416, 1), t.Sprm(0x2417, 1), t.Sprm(0xD608), t.U16(uint16(len(body)+1)), body)
}

// A cell of a Word table is text without parts: it is declared hidden as
// a whole when any of its text is. What a cell under a merge holds is
// not shown, and is kept: it joins the merge's first cell.
func TestWordTableCellsDeclareHiddenText(tt *testing.T) {
	hidden, in := t.Sprm(0x083C, 1), t.Sprm(0x2416, 1)
	cell := func(s string) t.DocPara { return t.DocPara{Text: s, Mark: 7, Papx: in} }
	data := wordFileOf(t.DocFile{Main: []t.DocPara{
		{Text: "Seen and hidden", Mark: 7, Papx: in, Runs: []t.DocRun{{Len: 4}, {Len: 11, Chpx: hidden}}}, cell("plain"),
		{Text: "", Mark: 7, Papx: wordRow(nil, 0, 100, 200)},
		cell("top"), cell("x"),
		{Text: "", Mark: 7, Papx: wordRow([]uint16{0x0060}, 0, 100, 200)},
		{Text: "under", Mark: 7, Papx: in, Runs: []t.DocRun{{Len: 5, Chpx: hidden}}}, cell("y"),
		{Text: "", Mark: 7, Papx: wordRow([]uint16{0x0020}, 0, 100, 200)},
	}})
	doc := mustExtract(tt, data, nil)
	b := doc.Parts[0].Blocks
	if len(b) != 1 || b[0].Kind != gofastcore.KindTable {
		tt.Fatalf("blocks: %+v", b)
	}
	const h = gofastcore.DisplayHidden
	tbl := b[0].Table
	if want := [][]string{{"Seen and hidden", "plain"}, {"top\nunder", "x"}, {"", "y"}}; !reflect.DeepEqual(tbl.Rows, want) {
		tt.Errorf("rows: %q", tbl.Rows)
	}
	want := []gofastcore.DisplayCells{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Display: h}, {Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Display: h}}
	if !reflect.DeepEqual(tbl.Display, want) || b[0].Display != h {
		tt.Errorf("declared: %+v, the block %v", tbl.Display, b[0].Display)
	}
	if b[0].DisplayWhole() != 0 {
		tt.Errorf("the whole table is declared %v", b[0].DisplayWhole())
	}
}

// A table in a header is one block of the header: its rows on lines and
// its cells parted by tabs, as go-fast-ooxml and go-fast-odf write it. A
// cell is text without parts: one that holds hidden text is hidden as a
// whole, a span of the header's text, and its formatting is not kept.
func TestWordHeaderTableIsOneBlock(tt *testing.T) {
	hidden, bold, in := t.Sprm(0x083C, 1), t.Sprm(0x0835, 1), t.Sprm(0x2416, 1)
	rowEnd := t.DocPara{Text: "", Mark: 7, Papx: t.Cat(in, t.Sprm(0x2417, 1))}
	data := wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "Body."}}, Header: []t.DocPara{
		{Text: "Seen and hidden", Mark: 7, Papx: in, Runs: []t.DocRun{{Len: 4}, {Len: 11, Chpx: hidden}}},
		{Text: "a bold cell", Mark: 7, Papx: in, Runs: []t.DocRun{{Len: 2}, {Len: 4, Chpx: bold}, {Len: 5}}},
		rowEnd,
		{Text: "second", Papx: in}, {Text: "row", Mark: 7, Papx: in}, {Text: "end", Mark: 7, Papx: in},
		rowEnd,
	}})
	const h = gofastcore.DisplayHidden
	b := mustExtract(tt, data, &gofastcore.Options{Spans: true}).Parts[0].Blocks
	if len(b) != 2 || b[0].Kind != gofastcore.KindHeader {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := "Seen and hidden\ta bold cell\nsecond row\tend"; b[0].Text != want {
		tt.Errorf("text %q, want %q", b[0].Text, want)
	}
	if want := []gofastcore.Span{{Start: 0, End: 15, Display: h}}; !reflect.DeepEqual(b[0].Spans, want) || b[0].Display != h {
		tt.Errorf("spans %+v, display %v", b[0].Spans, b[0].Display)
	}
}

// Text a tracked change removed is a note, one for each removal, built
// as a paragraph's text is: it keeps its formatting, and what the file
// hides of it. Where all of it was hidden text the note is hidden as a
// whole; where part of it was, a span covers that part. go-fast-ooxml
// and go-fast-odf give the same.
func TestWordDeletedHiddenText(tt *testing.T) {
	hidden, bold, del := t.Sprm(0x083C, 1), t.Sprm(0x0835, 1), t.Sprm(0x0800, 1)
	data := wordFileOf(t.DocFile{Main: []t.DocPara{
		{Text: "Kept gone hid. Kept.", Runs: []t.DocRun{{Len: 5}, {Len: 5, Chpx: del}, {Len: 4, Chpx: t.Cat(del, hidden)}, {Len: 6}}},
		{Text: "All of it. Kept.", Runs: []t.DocRun{{Len: 4, Chpx: t.Cat(del, hidden)}, {Len: 6, Chpx: t.Cat(del, hidden, bold)}, {Len: 6}}},
	}})
	const h = gofastcore.DisplayHidden
	b := mustExtract(tt, data, &gofastcore.Options{Spans: true}).Parts[0].Blocks
	if len(b) != 4 || b[0].Text != "Kept  Kept." || b[2].Text != "Kept." {
		tt.Fatalf("blocks: %+v", b)
	}
	note := b[1]
	if want := []gofastcore.Span{{Start: 4, End: 9, Display: h}}; note.Kind != gofastcore.KindNote || note.Text != "gone hid." ||
		!reflect.DeepEqual(note.Spans, want) || note.Display != h || note.DisplayWhole() != 0 {
		tt.Errorf("removed text partly hidden: %q %+v %v", note.Text, note.Spans, note.Display)
	}
	if got := note.DisplayedText(h); got != "gone" {
		tt.Errorf("without its hidden text: %q", got)
	}
	note = b[3]
	if want := []gofastcore.Span{{Start: 4, End: 10, Style: gofastcore.StyleBold}}; note.Kind != gofastcore.KindNote || note.Text != "All of it." ||
		!reflect.DeepEqual(note.Spans, want) || note.DisplayWhole() != h {
		tt.Errorf("removed text all hidden: %q %+v %v", note.Text, note.Spans, note.Display)
	}

	// Removed text that was a link keeps where it led.
	code := "\x13 HYPERLINK \"https://example.com/\" \x14"
	data = wordFileOf(t.DocFile{Main: []t.DocPara{
		{Text: code + "gone\x15 Kept.", Runs: []t.DocRun{{Len: len(code)}, {Len: 4, Chpx: del}, {Len: 7}}},
	}})
	b = mustExtract(tt, data, &gofastcore.Options{Spans: true}).Parts[0].Blocks
	if want := []gofastcore.Span{{Start: 0, End: 4, Href: "https://example.com/"}}; len(b) != 2 || b[1].Text != "gone" || !reflect.DeepEqual(b[1].Spans, want) {
		tt.Errorf("a removed link: %+v", b)
	}
}

// A hidden group of a slide hides the shapes in it. In a table made of
// a group's shapes, the cell of a hidden shape is declared hidden; where
// every text of the table is a hidden shape's, the table is.
func TestPresentationHiddenGroupsAndCells(tt *testing.T) {
	hid := []t.ArtProp{{ID: 0x03BF, Value: hiddenShape}}
	cell := func(x, y int32, text string, props ...t.ArtProp) t.PPTShape {
		return t.PPTShape{Child: &[4]int32{x, y, x + 100, y + 50}, Text: t.PPTText(4, text), Props: props}
	}
	table := []t.ArtProp{{ID: 0x039F, Value: 1}}
	deck := pptDeck{slides: []pptSlide{{
		shapes: [][]byte{
			// A hidden group.
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 1000, 1000}, Top: 2400, Left: 800, Right: 3200, Bottom: 4000, Props: hid},
				t.PPTShape{Child: &[4]int32{500, 500, 1000, 1000}, Text: t.PPTText(4, "in a hidden group")},
			),
			// A table with one hidden cell.
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 800, Left: 800, Right: 2400, Bottom: 1600, Props: table},
				cell(0, 0, "a"), cell(100, 0, "b", hid...), cell(0, 50, "c"), cell(100, 50, "d"),
			),
			// A table that is hidden as a group.
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 4200, Left: 800, Right: 2400, Bottom: 5000,
					Props: []t.ArtProp{{ID: 0x039F, Value: 1}, {ID: 0x03BF, Value: hiddenShape}}},
				cell(0, 0, "e"), cell(100, 0, "f"),
			),
		},
		layout: 1,
	}}}
	const h = gofastcore.DisplayHidden
	b := mustExtract(tt, deck.bytes(), nil).Parts[0].Blocks
	if len(b) != 3 {
		tt.Fatalf("blocks: %+v", b)
	}
	byText := map[string]gofastcore.Block{}
	for _, x := range b {
		key := x.Text
		if x.Table != nil {
			key = x.Table.Rows[0][0]
		}
		byText[key] = x
	}
	if x := byText["in a hidden group"]; x.DisplayWhole() != h {
		tt.Errorf("the shape of a hidden group: %+v", x)
	}
	x := byText["a"]
	if want := []gofastcore.DisplayCells{{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Display: h}}; x.Table == nil || !reflect.DeepEqual(x.Table.Display, want) || x.Display != h || x.DisplayWhole() != 0 {
		tt.Errorf("the table with a hidden cell: %+v %+v", x, x.Table)
	}
	if x := byText["e"]; x.Table == nil || x.Table.Display != nil || x.DisplayWhole() != h {
		tt.Errorf("the hidden table: %+v %+v", x, x.Table)
	}
}

// wordShape is a shape of a Word drawing: its number, its properties,
// and whether it is its group's own shape.
func wordShape(id uint32, group bool, props ...t.ArtProp) []byte {
	flags := uint32(0x0A00)
	if group {
		flags |= 1
	}
	return t.ArtContainer(0xF004, t.Art(2, 1, 0xF00A, t.Cat(t.U32(id), t.U32(flags))...), t.ArtProps(props...))
}

// wordDrawing is the drawing layer of a document with one drawing, of
// the main text, that holds the shapes and groups given.
func wordDrawing(shapes ...[]byte) []byte {
	top := wordShape(1, true)
	return t.Cat(t.ArtContainer(0xF000), []byte{0},
		t.ArtContainer(0xF002, t.ArtContainer(0xF003, append([][]byte{top}, shapes...)...)))
}

// In a Word document a shape anchored in hidden text is hidden with it,
// a hidden group hides the shapes in it, and the text box of a hidden
// shape that no anchor in the text holds is declared hidden where it is
// given, after the text.
func TestWordHiddenShapes(tt *testing.T) {
	hidden := t.Sprm(0x083C, 1)
	box := func(n uint32) t.ArtProp { return t.ArtProp{ID: 0x0080, Value: n << 16} }
	hid := t.ArtProp{ID: 0x03BF, Value: hiddenShape}
	data := wordFileOf(t.DocFile{
		Main: []t.DocPara{
			// The second anchor stands in hidden text.
			{Text: "One \x08 two \x08 three.", Runs: []t.DocRun{{Len: 4}, {Len: 1, Chpx: t.Sprm(0x0855, 1)}, {Len: 5},
				{Len: 1, Chpx: t.Cat(hidden, t.Sprm(0x0855, 1))}, {Len: 7}}},
		},
		Drawing: wordDrawing(
			wordShape(10, false, box(1)),
			wordShape(11, false, box(2)),
			// A hidden group: its own shape, then a text box that no
			// anchor names.
			t.ArtContainer(0xF003, wordShape(12, true, hid), wordShape(13, false, box(3))),
			// A group that is not hidden.
			t.ArtContainer(0xF003, wordShape(14, true), wordShape(15, false, box(4))),
		),
		Anchors: []t.DocAnchor{{CP: 4, Shape: 10}, {CP: 10, Shape: 11}},
		TextBoxes: [][]t.DocPara{{{Text: "shown box"}}, {{Text: "box in hidden text"}},
			{{Text: "box of a hidden group"}}, {{Text: "box of a group"}}},
	})
	const h = gofastcore.DisplayHidden
	got := map[string]gofastcore.Display{}
	for _, b := range mustExtract(tt, data, nil).Parts[0].Blocks {
		got[b.Text] = b.DisplayWhole()
	}
	want := map[string]gofastcore.Display{
		"One  two  three.": 0, "shown box": 0, "box in hidden text": h, "box of a hidden group": h, "box of a group": 0,
	}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got %v, want %v", got, want)
	}
}

// On a sheet a hidden group hides the shapes in it. The sheet's drawing
// comes in pieces, one for each shape: the group is begun in one and
// holds the shapes of those that follow, up to where it says it ends.
func TestWorkbookHiddenGroup(tt *testing.T) {
	shape := func(id uint32, col, row uint16, props ...t.ArtProp) []byte { return t.ArtShape(id, col, row, props...) }
	// The group: its header, which says how long it is, and its own
	// shape, which says the group is hidden. Its two shapes follow in
	// pieces of their own.
	own := shape(10, 0, 0, t.ArtProp{ID: 0x03BF, Value: hiddenShape})
	in1, in2 := shape(11, 1, 1), shape(12, 1, 3)
	group := t.Art(0xF, 0, 0xF003, t.Cat(own, in1, in2)...)
	head := group[:8+len(own)]
	sheet := [][]byte{
		t.Label(0, 0, 0, "x"),
		t.MsoDrawing(head), t.Obj(0, 10),
		t.MsoDrawing(in1), t.Obj(6, 11), t.TextObject("in the hidden group"),
		t.MsoDrawing(in2), t.Obj(6, 12), t.TextObject("also in it"),
		// After the group's end: a shape that is not in it.
		t.MsoDrawing(shape(13, 1, 5)), t.Obj(6, 13), t.TextObject("after the group"),
	}
	doc := mustExtract(tt, book(nil, t.Sheet{Name: "Data", Records: sheet}), nil)
	got := map[string]gofastcore.Display{}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindParagraph {
			got[b.Text] = b.DisplayWhole()
		}
	}
	const h = gofastcore.DisplayHidden
	if want := map[string]gofastcore.Display{"in the hidden group": h, "also in it": h, "after the group": 0}; !reflect.DeepEqual(got, want) {
		tt.Errorf("got %v, want %v", got, want)
	}
}

// A footnote's text is its own: the text a tracked change removed from
// it, and the code of a field in it, are notes that follow it, as they
// follow a paragraph, and no lines of it.
func TestWordFootnoteTextIsItsOwn(tt *testing.T) {
	del := t.Sprm(0x0800, 1)
	data := wordFileOf(t.DocFile{
		Main: []t.DocPara{{Text: "A claim.\x02"}},
		Footnotes: [][]t.DocPara{{{Text: "\x02 Note gone kept, page \x13 PAGE \x147\x15.",
			Runs: []t.DocRun{{Len: 7}, {Len: 5, Chpx: del}, {Len: 21}}}}},
	})
	b := mustExtract(tt, data, nil).Parts[0].Blocks
	if len(b) != 4 {
		tt.Fatalf("blocks: %+v", b)
	}
	if b[1].Kind != gofastcore.KindFootnote || b[1].Text != "Note kept, page 7." {
		tt.Errorf("the footnote: %q", b[1].Text)
	}
	if b[2].Kind != gofastcore.KindNote || b[2].Attrs[gofastcore.AttrNoteType] != gofastcore.NoteDeletion || b[2].Text != "gone" {
		tt.Errorf("the text removed: %+v", b[2])
	}
	if b[3].Kind != gofastcore.KindNote || b[3].Attrs[gofastcore.AttrNoteType] != gofastcore.NoteField || b[3].Text != "PAGE" {
		tt.Errorf("the field's code: %+v", b[3])
	}
}

// A table in a footnote is text of it, written as lines: its rows on
// lines and its cells parted by tabs.
func TestWordTableInFootnote(tt *testing.T) {
	in := t.Sprm(0x2416, 1)
	cell := func(s string) t.DocPara { return t.DocPara{Text: s, Mark: 7, Papx: in} }
	data := wordFileOf(t.DocFile{
		Main: []t.DocPara{{Text: "A claim.\x02"}},
		Footnotes: [][]t.DocPara{{{Text: "\x02 See:"}, cell("a"), cell("b"),
			{Text: "", Mark: 7, Papx: t.Cat(in, t.Sprm(0x2417, 1))}, {Text: "End."}}},
	})
	b := mustExtract(tt, data, nil).Parts[0].Blocks
	if len(b) != 2 || b[1].Kind != gofastcore.KindFootnote || b[1].Text != "See:\na\tb\nEnd." {
		tt.Errorf("blocks: %+v", b)
	}
}

// A row of a Word table is hidden as a whole where the mark that ends
// it is hidden text: the row is one region of the table, whatever its
// cells hold. Where every row is hidden, the table is. A row of which
// only the cells' text is hidden keeps its hidden cells.
func TestWordHiddenTableRows(tt *testing.T) {
	hidden, in := t.Sprm(0x083C, 1), t.Sprm(0x2416, 1)
	const h = gofastcore.DisplayHidden
	cell := func(s string) t.DocPara { return t.DocPara{Text: s, Mark: 7, Papx: in} }
	hid := func(s string) t.DocPara {
		return t.DocPara{Text: s, Mark: 7, Papx: in, Runs: []t.DocRun{{Len: len(s), Chpx: hidden}}}
	}
	rowEnd := func(gone bool) t.DocPara {
		p := t.DocPara{Text: "", Mark: 7, Papx: wordRow(nil, 0, 100, 200)}
		if gone {
			p.MarkChpx = hidden
		}
		return p
	}
	data := wordFileOf(t.DocFile{Main: []t.DocPara{
		cell("a"), cell("b"), rowEnd(false),
		cell("shown text"), cell("in a hidden row"), rowEnd(true),
		hid("hidden text"), cell("in a shown row"), rowEnd(false),
		{Text: "Between."},
		cell("all"), cell("gone"), rowEnd(true),
	}})
	b := mustExtract(tt, data, nil).Parts[0].Blocks
	if len(b) != 3 || b[0].Table == nil || b[2].Table == nil {
		tt.Fatalf("blocks: %+v", b)
	}
	want := []gofastcore.DisplayCells{
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 2, Display: h},
		{Row: 2, Col: 0, RowSpan: 1, ColSpan: 1, Display: h},
	}
	got := append([]gofastcore.DisplayCells(nil), b[0].Table.Display...)
	sort.Slice(got, func(i, j int) bool { return got[i].Row < got[j].Row })
	if !reflect.DeepEqual(got, want) || b[0].Display != h || b[0].DisplayWhole() != 0 {
		tt.Errorf("the table: %+v, the block %v", b[0].Table.Display, b[0].Display)
	}
	if b[2].Table.Display != nil || b[2].DisplayWhole() != h {
		tt.Errorf("a table of hidden rows: %+v %v", b[2].Table.Display, b[2].Display)
	}
}

// A picture in the line of the text is a block after its paragraph. One
// that stands in hidden text is hidden; one in a footnote follows the
// footnote, and its description is no line of the footnote's text.
func TestWordPicturesInHiddenTextAndInNotes(tt *testing.T) {
	hidden := t.Sprm(0x083C, 1)
	first, second := wordInlinePicture("in hidden text"), wordInlinePicture("in a note")
	at := wordPictureAt
	streams := t.WordStreams(t.DocFile{
		Main: []t.DocPara{{Text: "Seen \x01 text.\x02", Runs: []t.DocRun{{Len: 5}, {Len: 1, Chpx: t.Cat(hidden, at(0))}, {Len: 7}}}},
		Footnotes: [][]t.DocPara{{{Text: "\x02 Note \x01 end.",
			Runs: []t.DocRun{{Len: 7}, {Len: 1, Chpx: at(len(first))}, {Len: 5}}}}},
	})
	streams["Data"] = t.Cat(first, second)
	b := mustExtract(tt, cfbtest.Compound(streams), nil).Parts[0].Blocks
	if len(b) != 4 {
		tt.Fatalf("blocks: %+v", b)
	}
	const h = gofastcore.DisplayHidden
	if b[0].Text != "Seen  text." || b[1].Kind != gofastcore.KindImage || b[1].Text != "in hidden text" || b[1].DisplayWhole() != h {
		tt.Errorf("the picture in hidden text: %+v %+v", b[0], b[1])
	}
	if b[2].Kind != gofastcore.KindFootnote || b[2].Text != "Note  end." {
		tt.Errorf("the footnote: %+v", b[2])
	}
	if b[3].Kind != gofastcore.KindImage || b[3].Text != "in a note" || b[3].Display != 0 {
		tt.Errorf("the picture in the note: %+v", b[3])
	}
}

// wordInlinePicture is a picture in the line of the text as the Data
// stream keeps it: its length and its header's, then the shape that
// holds it, with its description (none if alt is empty) and the picture.
func wordInlinePicture(alt string) []byte {
	blip := t.Art(0, 0x6E0, 0xF01E, t.Cat(make([]byte, 16), []byte{0xFF}, t.PNG(4, 3))...)
	var props []t.ArtProp
	if alt != "" {
		props = append(props, t.ArtProp{ID: 0x0381, Text: alt})
	}
	shape := t.ArtContainer(0xF004, t.ArtProps(props...), blip)
	const header = 68
	return t.Cat(t.U32(uint32(header+len(shape))), t.U16(header), make([]byte, header-6), shape)
}

// wordPictureAt is the properties of the character that stands for a
// picture in the line of the text, kept at n in the Data stream.
func wordPictureAt(n int) []byte {
	return t.Cat(t.Sprm(0x0855, 1), t.Sprm(0x6A03, byte(n), byte(n>>8), byte(n>>16), byte(n>>24)))
}

// A picture in a Word header or footer is an image block among the
// header's blocks, after the paragraph it is in, with its description,
// or none: go-fast-ooxml, go-fast-odf and go-fast-rtf keep a header's
// pictures as pictures. One that stands in hidden text is hidden, and so
// is every picture of a story the document's settings switch off. A
// picture is given each time a story has it; the text, once.
func TestWordPicturesInHeaders(tt *testing.T) {
	hidden := t.Sprm(0x083C, 1)
	logo, plain, gone, first := wordInlinePicture("Company logo"), wordInlinePicture(""), wordInlinePicture("in hidden text"), wordInlinePicture("first page")
	at := []int{0, len(logo), len(logo) + len(plain), len(logo) + len(plain) + len(gone)}
	pic := func(text string, before, n int, chpx ...byte) t.DocPara {
		return t.DocPara{Text: text, Runs: []t.DocRun{{Len: before}, {Len: 1, Chpx: t.Cat(chpx, wordPictureAt(n))}, {Len: len(text) - before - 1}}}
	}
	headers := [][]t.DocPara{
		// The header of even pages, of odd pages, the footers of both,
		// and the header and footer of the first page.
		nil,
		{pic("Logo \x01 here", 5, at[0]), pic("\x01", 0, at[1]), pic("Hid \x01.", 4, at[2], hidden...)},
		nil, {{Text: "Page footer"}},
		// The first page's header, which no section shows.
		{pic("Logo \x01 here", 5, at[3])},
		nil,
	}
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{{Text: "Body."}}, Headers: headers,
		Sections: []t.DocSection{{CP: 0}}, Dop: []byte{0, 0, 0, 0}})
	streams["Data"] = t.Cat(logo, plain, gone, first)
	var got []string
	for _, b := range mustExtract(tt, cfbtest.Compound(streams), nil).Parts[0].Blocks {
		line := b.Kind.String() + " " + b.Text
		if b.Image != nil {
			line += " [" + b.Image.ID + "]"
		}
		if b.Display != 0 {
			line += " (" + b.Display.String() + ")"
		}
		got = append(got, line)
	}
	want := []string{
		"header Logo  here", "image Company logo [image-d0.png]",
		"image  [image-d" + strconv.Itoa(at[1]) + ".png]",
		"header Hid .", "image in hidden text [image-d" + strconv.Itoa(at[2]) + ".png] (hidden)",
		"image first page [image-d" + strconv.Itoa(at[3]) + ".png] (hidden)",
		"paragraph Body.", "footer Page footer",
	}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// What is anchored in a Word header or footer, on the drawing of the
// headers, is given there as go-fast-ooxml gives what a header part
// anchors: after the paragraph it is anchored in, a picture as an image
// block with its description, and the paragraphs of a text box as lines
// of the header. A hidden shape is hidden, with its text. The text boxes
// of the headers are counted apart from those of the main text: the
// main text's text box of the same number, which no anchor holds, is
// given after the text, and is not hidden with the header's.
func TestWordShapesAnchoredInHeaders(tt *testing.T) {
	box := func(n uint32) t.ArtProp { return t.ArtProp{ID: 0x0080, Value: n << 16} }
	blip := func(n uint32) t.ArtProp { return t.ArtProp{ID: 0x0104, Value: n} }
	alt := func(s string) t.ArtProp { return t.ArtProp{ID: 0x0381, Text: s} }
	hid := t.ArtProp{ID: 0x03BF, Value: hiddenShape}
	special := t.Sprm(0x0855, 1) // the characters that stand for shapes
	// The store of pictures, then the drawing of the main text (0) and
	// that of the headers (1).
	png := t.Art(0, 0x6E0, 0xF01E, t.Cat(make([]byte, 16), []byte{0xFF}, t.PNG(4, 3))...)
	entry := t.Art(2, 6, 0xF007, t.Cat([]byte{6, 6}, make([]byte, 16), t.U16(0xFF), t.U32(uint32(len(png))), t.U32(1), t.U32(0), []byte{0, 0, 0, 0}, png)...)
	group := t.ArtContainer(0xF000, t.Art(0, 0, 0xF006, make([]byte, 16)...), t.ArtContainer(0xF001, entry))
	drawing := func(shapes ...[]byte) []byte {
		return t.ArtContainer(0xF002, t.ArtContainer(0xF003, append([][]byte{wordShape(1, true)}, shapes...)...))
	}
	main := drawing(wordShape(10, false, box(1)))
	header := drawing(wordShape(20, false, blip(1), alt("Header logo")), wordShape(21, false, box(1), hid), wordShape(22, false, blip(1), hid))
	data := wordFileOf(t.DocFile{
		Main: []t.DocPara{{Text: "Body text."}},
		// The odd pages' header: its two anchors in the first paragraph,
		// one in the second.
		Header: []t.DocPara{
			{Text: "Top \x08\x08 line", Runs: []t.DocRun{{Len: 4}, {Len: 2, Chpx: special}, {Len: 5}}},
			{Text: "Under \x08", Runs: []t.DocRun{{Len: 6}, {Len: 1, Chpx: special}}},
		},
		Drawing:      t.Cat(group, []byte{0}, main, []byte{1}, header),
		HdrAnchors:   []t.DocAnchor{{CP: 4, Shape: 20}, {CP: 5, Shape: 21}, {CP: 18, Shape: 22}},
		TextBoxes:    [][]t.DocPara{{{Text: "body box"}}},
		HdrTextBoxes: [][]t.DocPara{{{Text: "header box"}, {Text: "second line"}}},
	})
	var got []string
	for _, b := range mustExtract(tt, data, nil).Parts[0].Blocks {
		line := b.Kind.String() + " " + b.Text
		if b.Image != nil {
			line += " [" + b.Image.ID + "]"
		}
		if b.Display != 0 {
			line += " (" + b.Display.String() + ")"
		}
		got = append(got, line)
	}
	want := []string{
		"header Top  line", "image Header logo [image1.png]", "header header box (hidden)", "header second line (hidden)",
		"header Under", "image  [image1.png] (hidden)",
		"paragraph Body text.", "paragraph body box",
	}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A table inside a cell is text of that cell. A row of it that the file
// hides, by hiding the mark that ends it, is hidden text of the cell,
// and a cell is text without parts: the cell is declared hidden as a
// whole.
func TestWordHiddenRowOfATableInACell(tt *testing.T) {
	hidden, in := t.Sprm(0x083C, 1), t.Sprm(0x2416, 1)
	// A paragraph of a table inside a cell says how deep it is; its
	// cells and rows end with paragraph marks that say which they end.
	deep := t.Cat(in, t.Sprm(0x6649, 2, 0, 0, 0))
	innerCell := func(s string) t.DocPara { return t.DocPara{Text: s, Papx: t.Cat(deep, t.Sprm(0x244B, 1))} }
	innerRow := func(gone bool) t.DocPara {
		p := t.DocPara{Text: "", Papx: t.Cat(deep, t.Sprm(0x244B, 1), t.Sprm(0x244C, 1))}
		if gone {
			p.MarkChpx = hidden
		}
		return p
	}
	cell := func(s string) t.DocPara { return t.DocPara{Text: s, Mark: 7, Papx: in} }
	for _, gone := range []bool{true, false} {
		data := wordFileOf(t.DocFile{Main: []t.DocPara{
			innerCell("a"), innerCell("b"), innerRow(gone),
			cell("outer"), cell("plain"),
			{Text: "", Mark: 7, Papx: wordRow(nil, 0, 100, 200)},
		}})
		b := mustExtract(tt, data, nil).Parts[0].Blocks
		if len(b) != 1 || b[0].Table == nil || len(b[0].Table.Rows) != 1 || b[0].Table.Rows[0][1] != "plain" {
			tt.Fatalf("blocks: %+v", b)
		}
		var want []gofastcore.DisplayCells
		var declared gofastcore.Display
		if gone {
			declared = gofastcore.DisplayHidden
			want = []gofastcore.DisplayCells{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Display: declared}}
		}
		if !reflect.DeepEqual(b[0].Table.Display, want) || b[0].Display != declared {
			tt.Errorf("hidden %v: the cell %q, declared %+v, the block %v", gone, b[0].Table.Rows[0][0], b[0].Table.Display, b[0].Display)
		}
	}
}

// A comment on a cell of a table of a sheet follows that table, with
// the cell it is on as its place. A table beside it that begins on a
// row between the table's first and the comment's does not come between
// them. A comment on a cell outside every table stays at its cell.
func TestWorkbookNotesFollowTheirTable(tt *testing.T) {
	recs := [][]byte{
		// A table at A1:A4, and one at D2:D3 beside it.
		t.Label(0, 0, 0, "a1"), t.Label(1, 0, 0, "a2"), t.Label(2, 0, 0, "a3"), t.Label(3, 0, 0, "a4"),
		t.Label(1, 3, 0, "d2"), t.Label(2, 3, 0, "d3"),
		t.Comment(3, 0, 1, "Ann", "on a4"), t.Comment(2, 3, 2, "Ann", "on d3"), t.Comment(7, 7, 3, "Ann", "on no table"),
	}
	doc := mustExtract(tt, book(nil, t.Sheet{Name: "S", Records: recs}), nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		switch {
		case b.Table != nil:
			got = append(got, "table "+b.Loc.Range)
		default:
			got = append(got, "note "+b.Loc.Range+" "+b.Text)
		}
	}
	want := []string{"table A1:A4", "note A4 on a4", "table D2:D3", "note D3 on d3", "note H8 on no table"}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got %q, want %q", got, want)
	}
}

// A header or footer the document's own settings switch off is hidden:
// an even-page one where the document does not have different odd and
// even pages (the Dop's fFacingPages), a first-page one where no section
// that uses it has a different first page (sprmSFTitlePage). A section
// whose story is empty uses the one of the section before it. The same
// text in a story that is shown and in one that is switched off is
// given once, shown.
func TestWordSwitchedOffHeaders(tt *testing.T) {
	titlePage := t.Sprm(0x300A, 1)
	para := func(text string) []t.DocPara { return []t.DocPara{{Text: text}} }
	headers := [][]t.DocPara{
		// The first section: no first page of its own.
		para("Shared"), para("Odd header"), {{Text: "\x13 PAGE \x141\x15"}}, para("Page footer"), para("First header one"), nil,
		// The second: no first page of its own; it uses the first's
		// first-page header.
		nil, para("Shared"), nil, nil, nil, para("First footer two"),
		// The third has a first page, with a header of its own and the
		// second's footer.
		nil, nil, nil, nil, para("First header three"), nil,
	}
	file := func(facing byte, sections bool) []byte {
		d := t.DocFile{Main: []t.DocPara{{Text: "One."}, {Text: "Two."}, {Text: "Three."}}, Headers: headers, Dop: []byte{facing, 0, 0, 0}}
		if sections {
			d.Sections = []t.DocSection{{CP: 0}, {CP: 5}, {CP: 10, Sepx: titlePage}}
		}
		return wordFileOf(d)
	}
	describe := func(blocks []gofastcore.Block) []string {
		var out []string
		for _, b := range blocks {
			line := b.Kind.String() + " " + b.Text
			if b.Display != 0 {
				line += " (" + b.Display.String() + ")"
			}
			out = append(out, line)
		}
		return out
	}
	body := []string{"paragraph One.", "paragraph Two.", "paragraph Three."}
	cases := []struct {
		name            string
		facing          byte
		sections        bool
		headers, footer []string
	}{
		{"odd and even pages the same", 0, true,
			[]string{"header Shared", "header Odd header", "header First header one (hidden)", "header First header three"},
			[]string{"footer 1 (hidden)", "note PAGE (hidden)", "footer Page footer", "footer First footer two"}},
		{"different odd and even pages", 1, true,
			[]string{"header Shared", "header Odd header", "header First header one (hidden)", "header First header three"},
			[]string{"footer 1", "note PAGE", "footer Page footer", "footer First footer two"}},
		{"no section table", 0, false,
			[]string{"header Shared", "header Odd header", "header First header one", "header First header three"},
			[]string{"footer 1", "note PAGE", "footer Page footer", "footer First footer two"}},
	}
	for _, c := range cases {
		doc := mustExtract(tt, file(c.facing, c.sections), nil)
		want := append(append(append([]string(nil), c.headers...), body...), c.footer...)
		if got := describe(doc.Parts[0].Blocks); !reflect.DeepEqual(got, want) {
			tt.Errorf("%s:\n%s\nwant\n%s", c.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// Word's special hidden switch (sprmCFSpecVanish, [MS-DOC] 2.6.1), which
// marks a line break that parts a paragraph's styles, is hidden text as
// the hidden switch is, and toggles what the style says as that does:
// go-fast-ooxml reads w:specVanish as w:vanish.
func TestWordSpecialHiddenText(tt *testing.T) {
	spec := func(v byte) []byte { return t.Sprm(0x0818, v) }
	styles := append(append([]t.DocStyle{}, docStyles...), t.DocStyle{Name: "Hidden", Base: 0, Chpx: t.Sprm(0x083C, 1)})
	data := wordFileOf(t.DocFile{Styles: styles, Main: []t.DocPara{
		{Text: "Lead-in\vthen the text.", Runs: []t.DocRun{{Len: 7}, {Len: 1, Chpx: t.Cat(t.Sprm(0x083C, 1), spec(1))}, {Len: 14}}},
		{Text: "Shown special.", Runs: []t.DocRun{{Len: 6}, {Len: 7, Chpx: spec(1)}, {Len: 1}}},
		{Text: "Off as style opposite.", Style: 8, Runs: []t.DocRun{{Len: 4, Chpx: spec(0)}, {Len: 9, Chpx: spec(0x80)}, {Len: 9, Chpx: spec(0x81)}}},
	}})
	const h = gofastcore.DisplayHidden
	b := mustExtract(tt, data, &gofastcore.Options{Spans: true}).Parts[0].Blocks
	if len(b) != 3 {
		tt.Fatalf("blocks: %+v", b)
	}
	want := []struct {
		text, shown string
	}{
		{"Lead-in\nthen the text.", "Lead-inthen the text."},
		{"Shown special.", "Shown ."},
		{"Off as style opposite.", "Off opposite."},
	}
	for i, w := range want {
		if b[i].Text != w.text || b[i].Display != h {
			tt.Errorf("%d: %q declared %v", i, b[i].Text, b[i].Display)
		}
		if got := b[i].DisplayedText(h); got != w.shown {
			tt.Errorf("%d: without its hidden text %q, want %q", i, got, w.shown)
		}
	}
}
