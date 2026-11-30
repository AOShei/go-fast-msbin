package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/cfb/cfbtest"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
)

// The changes to the properties of characters in a document of Word 6
// or 95: hidden text (92) and text a tracked change removed (65), each
// with a byte that turns it on or off; the size of the font (99), which
// takes two bytes, stands here for the changes that are passed over.
var (
	hidden6  = []byte{92, 1}
	removed6 = []byte{65, 1}
	sized6   = []byte{99, 24, 0}
)

func word6(tt *testing.T, d t.Word6Doc, o *gofastcore.Options) []gofastcore.Block {
	tt.Helper()
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), o)
	return doc.Parts[0].Blocks
}

// Hidden text of a document of Word 6 or 95 is declared, by a span of
// its paragraph, and so is hidden text in a footnote and in the cell of
// a table.
func TestWord6HiddenText(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	text := "Shown secret shown.\x02\r" + "cell hid\x07plain\x07\x07" + "Last.\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Footnotes: []string{"\x02 A note, partly hidden."},
		Runs: []t.Word6Run{
			{Len: 6, Chpx: sized6}, {Len: 7, Chpx: t.Cat(sized6, hidden6)}, {Len: 8}, // "Shown ", "secret ", "shown.\x02\r"
			{Len: 5}, {Len: 3, Chpx: hidden6}, {Len: 8}, // "cell ", "hid", "\x07plain\x07\x07"
			{Len: 6},                            // "Last.\r"
			{Len: 10}, {Len: 14, Chpx: hidden6}, // "\x02 A note, ", "partly hidden."
		}}, nil)
	if len(b) != 4 {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := []gofastcore.Span{{Start: 6, End: 13, Display: h}}; b[0].Text != "Shown secret shown." || !reflect.DeepEqual(b[0].Spans, want) || b[0].Display != h {
		tt.Errorf("%q: %+v, %v", b[0].Text, b[0].Spans, b[0].Display)
	}
	if got := b[0].DisplayedText(h); got != "Shown shown." {
		tt.Errorf("without its hidden text: %q", got)
	}
	if want := []gofastcore.Span{{Start: 7, End: 22, Display: h}}; b[1].Kind != gofastcore.KindFootnote || b[1].Text != "A note, partly hidden." ||
		!reflect.DeepEqual(b[1].Spans, want) || b[1].Display != h {
		tt.Errorf("the footnote: %q %+v %v", b[1].Text, b[1].Spans, b[1].Display)
	}
	want := []gofastcore.DisplayCells{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Display: h}}
	if b[2].Table == nil || !reflect.DeepEqual(b[2].Table.Rows, [][]string{{"cell hid", "plain"}}) || !reflect.DeepEqual(b[2].Table.Display, want) || b[2].Display != h {
		tt.Errorf("the table: %+v %+v", b[2], b[2].Table)
	}
	if b[3].Text != "Last." || b[3].Display != 0 || b[3].Spans != nil {
		tt.Errorf("the last paragraph: %+v", b[3])
	}
}

// Text a tracked change removed from a document of Word 6 or 95 is not
// text of its paragraph: it is a note after it, hidden where the text
// removed was hidden text.
func TestWord6RemovedText(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: "Kept gone hid. Kept.\rNext.\r",
		Runs: []t.Word6Run{{Len: 5}, {Len: 5, Chpx: removed6}, {Len: 4, Chpx: t.Cat(removed6, hidden6)}}}, nil)
	if len(b) != 3 || b[0].Text != "Kept  Kept." || b[2].Text != "Next." {
		tt.Fatalf("blocks: %+v", b)
	}
	note := b[1]
	if want := []gofastcore.Span{{Start: 4, End: 9, Display: h}}; note.Kind != gofastcore.KindNote || note.Text != "gone hid." ||
		note.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteDeletion || !reflect.DeepEqual(note.Spans, want) || note.DisplayWhole() != 0 {
		tt.Errorf("the text removed: %+v", note)
	}
}

// What a run says of hidden text is over what its paragraph's style
// says: on, off, as the style has it (128), or the opposite (129).
func TestWord6HiddenByStyle(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	d := t.Word6Doc{Lid: 0x0409, Text: "aaaa bbbb cccc dddd eeee\r", StyleChpx: hidden6,
		Runs: []t.Word6Run{{Len: 5}, {Len: 5, Chpx: []byte{92, 0}}, {Len: 5, Chpx: []byte{92, 128}}, {Len: 5, Chpx: []byte{92, 129}}, {Len: 5, Chpx: []byte{92, 1}}}}
	b := word6(tt, d, nil)
	if len(b) != 1 || b[0].Text != "aaaa bbbb cccc dddd eeee" {
		tt.Fatalf("blocks: %+v", b)
	}
	if got := b[0].DisplayedText(h); got != "bbbb dddd" {
		tt.Errorf("shown: %q, spans %+v", got, b[0].Spans)
	}
	// A paragraph whose style hides it, and whose runs say nothing, is
	// hidden as a whole.
	d.Runs = []t.Word6Run{{Len: len(d.Text)}}
	if b := word6(tt, d, nil); len(b) != 1 || b[0].DisplayWhole() != h {
		tt.Errorf("hidden by its style alone: %+v", b)
	}
}

// Where the page of the characters' properties is no such page (text,
// in a damaged file), nothing is declared of the text and none of it is
// lost.
func TestWord6PropertiesThatAreNot(tt *testing.T) {
	text := "Plain text of a paragraph.\rAnd another.\r"
	for _, page := range [][]byte{
		[]byte("\\\x01 and \\\x01 text where a page should be, A\x01 at some length to fill it"),
		append(make([]byte, 511), 200), // more runs than a page holds
		{0, 4, 0, 0, 40, 4, 0, 0, 250, 92, 1, 0},
	} {
		d := t.Word6Doc{Lid: 0x0409, Text: text, Runs: []t.Word6Run{{Len: 5, Chpx: hidden6}}, ChpxPage: page}
		b := word6(tt, d, nil)
		if len(b) != 2 || b[0].Text != "Plain text of a paragraph." || b[1].Text != "And another." || b[0].Display != 0 || b[1].Display != 0 {
			tt.Errorf("blocks: %+v", b)
		}
	}
}

// A row of a table of a document of Word 6 or 95 is hidden as a whole
// where the mark that ends it is hidden text.
func TestWord6HiddenTableRow(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	text := "a\x07b\x07\x07" + "c\x07d\x07\x07" + "End.\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text,
		Runs: []t.Word6Run{{Len: 5}, {Len: 4}, {Len: 1, Chpx: hidden6}}}, nil)
	if len(b) != 2 || b[0].Table == nil {
		tt.Fatalf("blocks: %+v", b)
	}
	want := []gofastcore.DisplayCells{{Row: 1, Col: 0, RowSpan: 1, ColSpan: 2, Display: h}}
	if !reflect.DeepEqual(b[0].Table.Rows, [][]string{{"a", "b"}, {"c", "d"}}) || !reflect.DeepEqual(b[0].Table.Display, want) || b[0].Display != h {
		tt.Errorf("the table: %+v %+v", b[0], b[0].Table)
	}
}
