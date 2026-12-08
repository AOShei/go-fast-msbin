package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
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

// With spans asked for, the formatting of a document of Word 6 or 95 is
// given: bold, italic, underline, strike-through, super- and subscript,
// as a run or its character style sets them, not its paragraph's style. A character style that
// hides its text hides the text it is given to.
func TestWord6Spans(tt *testing.T) {
	const h = gofastcore.DisplayHidden
	text := "plain bold ital under struck up down marked end\r"
	run := func(n int, chpx ...byte) t.Word6Run { return t.Word6Run{Len: n, Chpx: chpx} }
	d := t.Word6Doc{Lid: 0x0409, Text: text, StyleChpx: []byte{}, CharStyleChpx: []byte{92, 1, 86, 1},
		Runs: []t.Word6Run{run(6), run(5, 85, 1), run(5, 86, 1), run(6, 94, 1), run(7, 87, 1), run(3, 104, 1), run(5, 104, 2), run(7, 80, 1, 0), run(4)}}
	b := word6(tt, d, &gofastcore.Options{Spans: true})
	if len(b) != 1 || b[0].Text != "plain bold ital under struck up down marked end" {
		tt.Fatalf("blocks: %+v", b)
	}
	want := []gofastcore.Span{
		{Start: 6, End: 10, Style: gofastcore.StyleBold},
		{Start: 11, End: 15, Style: gofastcore.StyleItalic},
		{Start: 16, End: 21, Style: gofastcore.StyleUnderline},
		{Start: 22, End: 28, Style: gofastcore.StyleStrike},
		{Start: 29, End: 31, Style: gofastcore.StyleSuper},
		{Start: 32, End: 36, Style: gofastcore.StyleSub},
		{Start: 37, End: 43, Style: gofastcore.StyleItalic},
		{Start: 37, End: 44, Display: h},
	}
	got := append([]gofastcore.Span(nil), b[0].Spans...)
	if !sameSpans(got, want) {
		tt.Errorf("spans:\n%+v\nwant\n%+v", got, want)
	}
	// Without spans asked for, only what is hidden is said.
	b = word6(tt, d, nil)
	if len(b) != 1 || len(b[0].Spans) != 1 || b[0].Spans[0].Display != h || b[0].DisplayedText(h) != "plain bold ital under struck up down end" {
		tt.Errorf("without spans: %+v", b)
	}
	// A bold paragraph style, and runs that say nothing of bold, that
	// bold is the opposite of the style's, that it is as the style has
	// it, and that it is on. What the paragraph's style gives every run
	// is no span: only the last run's own bold is.
	d = t.Word6Doc{Lid: 0x0409, Text: "aaaa bbbb cccc dddd\r", StyleChpx: []byte{85, 1},
		Runs: []t.Word6Run{run(5), run(5, 85, 129), run(5, 85, 128), run(5, 85, 1)}}
	b = word6(tt, d, &gofastcore.Options{Spans: true})
	want = []gofastcore.Span{{Start: 15, End: 19, Style: gofastcore.StyleBold}}
	if len(b) != 1 || !sameSpans(b[0].Spans, want) {
		tt.Errorf("over a bold style: %+v", b)
	}
}

// sameSpans reports whether two lists hold the same spans, in any order.
func sameSpans(a, b []gofastcore.Span) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[gofastcore.Span]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

// A paragraph of a list of bullets in a document of Word 6 or 95 is a
// list item with its bullet: the character the file keeps for it, a
// code of a symbol font or a character of the document's code page.
func TestWord6Bullets(tt *testing.T) {
	// How a label is made: the format of its number (255 for none), the
	// characters of text before and after it, the font, where it starts,
	// and the text.
	anld := func(nfc, before, after byte, font uint16, text string) []byte {
		a := make([]byte, 52)
		a[0], a[1], a[2] = nfc, before, after
		a[6], a[7] = byte(font), byte(font>>8)
		a[10] = 1
		copy(a[20:], text)
		return a
	}
	// A paragraph's changes: the kind of list (11 bullets, 10 numbers,
	// 12 no label), an indent that is passed over, and the label.
	list := func(kind byte, a []byte) []byte {
		return t.Cat([]byte{13, kind, 17, 0x68, 0x01, 12, byte(len(a))}, a)
	}
	text := "Before.\rfirst\rsecond\rthird\rnumbered\rpaused\rAfter.\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Fonts: []string{"Times New Roman", "Symbol"},
		Paras: []t.Word6Para{
			{Len: 8},
			{Len: 6, Papx: list(11, anld(255, 1, 0, 1, "\xb7"))},   // a code of the Symbol font
			{Len: 7, Papx: list(11, anld(255, 1, 0, 0, "\x95"))},   // a bullet of the code page
			{Len: 6, Papx: list(11, anld(255, 1, 0, 0xFFFF, "o"))}, // in the paragraph's font
			{Len: 9, Papx: list(10, anld(0, 0, 1, 0xFFFF, "."))},   // a number (TestWord6Numbers)
			{Len: 7, Papx: list(12, anld(255, 1, 0, 1, "\xb7"))},   // of a list, with no label of its own
		}}, nil)
	got := []string{}
	for _, x := range b {
		got = append(got, x.Kind.String()+" ["+x.Marker+"] "+x.Text)
	}
	want := []string{
		"paragraph [] Before.",
		"list_item [\u2022] first",
		"list_item [\u2022] second",
		"list_item [o] third",
		"list_item [1.] numbered",
		"paragraph [] paused",
		"paragraph [] After.",
	}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got\n%q\nwant\n%q", got, want)
	}
	for _, x := range b {
		if x.Kind == gofastcore.KindListItem && x.Level != 1 {
			tt.Errorf("the level of %q: %d", x.Text, x.Level)
		}
	}
}

// A numbered paragraph of a document of Word 6 or 95 has its number,
// which Word counts as it lays the page out, as Word was seen to count
// it. The numbered paragraphs that follow one another, with paragraphs
// of bullets and with no label between them, count from their first
// number in their format; a paragraph with text that is in none of these
// lists, an outline level's among them, ends the run. Where Word was not
// seen, nothing is guessed: after an empty paragraph, with a descriptor
// that is not the run's or that numbers with the higher levels, the
// paragraphs have no number up to the next that ends the run. A page
// break inside a numbered paragraph does not count it twice; a section's
// mark ends its paragraph.
func TestWord6Numbers(tt *testing.T) {
	// How a label is made: the format of its number (255 for none), the
	// text before and after it, its first number and its flags.
	anld := func(nfc byte, before, after string, start uint16, flags byte) []byte {
		a := make([]byte, 52)
		a[0], a[1], a[2], a[3] = nfc, byte(len(before)), byte(len(after)), flags
		a[6], a[7] = 0xFF, 0xFF // the paragraph's font
		a[10], a[11] = byte(start), byte(start>>8)
		copy(a[20:], before+after)
		return a
	}
	list := func(kind byte, a []byte) []byte {
		return t.Cat([]byte{13, kind, 12, byte(len(a))}, a)
	}
	dot := anld(0, "", ".", 1, 0)
	type para struct {
		text string
		papx []byte
	}
	// Each document's paragraphs, and what is read of them.
	docs := []struct {
		paras []para
		want  []string
	}{{
		[]para{
			{"Intro.\r", nil},
			{"one\r", list(10, dot)},
			{"dot\r", list(11, anld(255, "o", "", 1, 0))}, // bullets in the run
			{"\r", list(12, dot)},                         // an empty one with no label
			{"two\r", list(10, dot)},
			{"no label\r", list(12, dot)},
			{"three\r", list(10, dot)},
		},
		[]string{"paragraph [] Intro.", "list_item [1.] one", "list_item [o] dot", "list_item [2.] two",
			"paragraph [] no label", "list_item [3.] three"},
	}, {
		[]para{
			{"one\r", list(10, dot)},
			{"\r", nil}, // an empty paragraph: not seen in a run
			{"lost\r", list(10, dot)},
			{"Text.\r", nil},
			{"third\r", list(10, anld(3, "(", ")", 3, 0))},
			{"fourth\r", list(10, anld(3, "(", ")", 3, 0))},
		},
		[]string{"list_item [1.] one", "paragraph [] lost", "paragraph [] Text.", "list_item [(C)] third", "list_item [(D)] fourth"},
	}, {
		[]para{
			{"one\r", list(10, dot)},
			{"Outline\r", list(2, dot)}, // an outline level: not counted, and it ends the run
			{"anew\r", list(10, dot)},
			{"other\r", list(10, anld(2, "", ".", 1, 0))}, // another descriptor in the run
			{"still\r", list(10, dot)},
			{"Plain.\r", nil}, // ends the run
			{"again\r", list(10, dot)},
		},
		[]string{"list_item [1.] one", "paragraph [] Outline", "list_item [1.] anew", "paragraph [] other",
			"paragraph [] still", "paragraph [] Plain.", "list_item [1.] again"},
	}, {
		[]para{
			{"with the levels\r", list(10, anld(0, "", ".", 1, 0x04))}, // fPrev
			{"Plain.\r", nil},
			{"page one\x0cpage two\r", list(10, dot)},
			{"after\r", list(10, dot)},
		},
		[]string{"paragraph [] with the levels", "paragraph [] Plain.", "list_item [1.] page one",
			"paragraph [] page two", "list_item [2.] after"},
	}, {
		// A section's mark ends its paragraph: the run of its
		// properties ends there.
		[]para{
			{"one\x0c", list(10, dot)},
			{"two\r", list(10, dot)},
		},
		[]string{"list_item [1.] one", "list_item [2.] two"},
	}}
	// Each document in bytes, and in UTF-16 as some files of Word 95
	// hold their text.
	for i, d := range docs {
		var text string
		var ps []t.Word6Para
		for _, p := range d.paras {
			text += p.text
			ps = append(ps, t.Word6Para{Len: len(p.text), Papx: p.papx})
		}
		for _, wide := range []bool{false, true} {
			b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Fonts: []string{"Times New Roman"}, Paras: ps, Wide: wide}, nil)
			got := []string{}
			for _, x := range b {
				got = append(got, x.Kind.String()+" ["+x.Marker+"] "+x.Text)
				if x.Kind == gofastcore.KindListItem && (x.Level != 1 || x.Ordered != (x.Marker != "o")) {
					tt.Errorf("%q: level %d, ordered %v", x.Text, x.Level, x.Ordered)
				}
			}
			if !reflect.DeepEqual(got, d.want) {
				tt.Errorf("document %d (wide %v): got\n%q\nwant\n%q", i+1, wide, got, d.want)
			}
		}
	}
}

// The headers and footers of a document of Word 6 or 95 are read, as a
// Word 97 document's are: before the text and after it, each text once,
// declared hidden where the document's settings switch off every story
// that has it (an even-page one where the pages do not face, a
// first-page one where no section has a first page of its own). A
// field's code is a note after its paragraph; a link's is where its
// text leads. Its comments are notes after the paragraph that refers to
// them, with their author's name.
func TestWord6HeadersFootersComments(tt *testing.T) {
	text := "Body\x05 text, \x13 HYPERLINK \"https://example.com/\" \x14a link\x15.\r" +
		"More \x13 INCLUDETEXT \"other.doc\" \x14included\x15 text.\r"
	d := t.Word6Doc{Lid: 0x0409, Text: text,
		Sections: []t.Word6Section{{Ihdt: 0x01 | 0x02 | 0x08 | 0x10}, {Ihdt: 0x02}},
		Headers:  []string{"Even header", "The header", "Page \x13 PAGE \x14" + "1\x15", "First header", "The header", "Unknown story"},
		Comments: []t.Word6Comment{{At: 4, Author: 1, Text: "A remark."}},
		Authors:  []string{"Ann", "Bob Author"}}
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), &gofastcore.Options{Spans: true})
	got := []string{}
	for _, b := range doc.Parts[0].Blocks {
		line := b.Kind.String() + " " + b.Text
		if b.Display == gofastcore.DisplayHidden {
			line += " (hidden)"
		}
		if a := b.Attrs[gofastcore.AttrAuthor]; a != "" {
			line += " by " + a
		}
		for _, sp := range b.Spans {
			if sp.Href != "" {
				line += " [" + b.Text[sp.Start:sp.End] + " -> " + sp.Href + "]"
			}
		}
		got = append(got, line)
	}
	want := []string{
		"header Even header (hidden)",
		"header The header",
		"header First header (hidden)",
		"paragraph Body text, a link. [a link -> https://example.com/]",
		"note A remark. by Bob Author",
		"paragraph More included text.",
		`note INCLUDETEXT "other.doc"`,
		"footer Page 1",
		"note PAGE",
	}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("got\n%q\nwant\n%q", got, want)
	}
	// The story past those the sections' flags account for is counted;
	// the field that brings in another file is an external reference.
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "1 header or footer (Word 6/95)" {
		tt.Errorf("%+v", doc.Warnings)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok {
		tt.Errorf("%+v", doc.Warnings)
	}
	// With pages that face and a first page of its own, every story is
	// shown.
	d.Facing, d.Sections[0].Title = true, true
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), nil)
	for _, b := range doc.Parts[0].Blocks {
		if b.Display == gofastcore.DisplayHidden {
			tt.Errorf("hidden: %+v", b)
		}
	}
}

// A run of a document of Word 6 or 95 is in the code page of its font's
// character set: German text in a Western font of a Japanese document
// is read as Western, and the Japanese in a Japanese font as Japanese.
func TestWord6MixedCodePages(tt *testing.T) {
	text := "zur\xfcck \x93\xfa\x96\x7b\r"
	font := func(n byte) []byte { return []byte{93, n, 0} } // sprmCFtc
	b := word6(tt, t.Word6Doc{Lid: 0x0411, Text: text, Fonts: []string{"Arial", "MS Mincho"}, FontCharsets: []byte{0, 128},
		Runs: []t.Word6Run{{Len: 7, Chpx: font(0)}, {Len: 5, Chpx: font(1)}}}, nil)
	if len(b) != 1 || b[0].Text != "zur\u00fcck \u65e5\u672c" {
		tt.Errorf("%+v", b)
	}
	// With spans asked for, the same.
	b = word6(tt, t.Word6Doc{Lid: 0x0411, Text: text, Fonts: []string{"Arial", "MS Mincho"}, FontCharsets: []byte{0, 128},
		Runs: []t.Word6Run{{Len: 7, Chpx: font(0)}, {Len: 5, Chpx: t.Cat(font(1), []byte{85, 1})}}}, &gofastcore.Options{Spans: true})
	if len(b) != 1 || b[0].Text != "zur\u00fcck \u65e5\u672c" {
		tt.Errorf("%+v", b)
	}
}
