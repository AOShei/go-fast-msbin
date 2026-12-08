package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The spans of a Word paragraph follow the rules all the go-fast
// libraries share (go-fast-core's blocktext). A span of a style or a
// link has no white space at its ends, one over white space alone is
// dropped, and two that say the same with only white space between them
// are one. A span of hidden text covers what the file hides, white space
// included, so that the text without it is the text Word shows.
func TestWordSpansFollowTheSharedRules(tt *testing.T) {
	bold, hidden := t.Sprm(0x0835, 1), t.Sprm(0x083C, 1)
	data := wordFileOf(t.DocFile{Main: []t.DocPara{
		// "bold " is bold with its space; "more" is bold again after a
		// plain space.
		{Text: "a bold  more z", Runs: []t.DocRun{{Len: 2}, {Len: 5, Chpx: bold}, {Len: 1}, {Len: 4, Chpx: bold}, {Len: 2}}},
		// The only hidden text is a space.
		{Text: "one two", Runs: []t.DocRun{{Len: 3}, {Len: 1, Chpx: hidden}, {Len: 3}}},
		// " hidden" is hidden with its space, and bold.
		{Text: "Closing hidden.", Runs: []t.DocRun{{Len: 7}, {Len: 7, Chpx: append(append([]byte{}, hidden...), bold...)}, {Len: 1}}},
	}})
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks
	if len(b) != 3 {
		tt.Fatalf("%d blocks", len(b))
	}
	if want := []gofastcore.Span{{Start: 2, End: 12, Style: gofastcore.StyleBold}}; b[0].Text != "a bold  more z" || !reflect.DeepEqual(b[0].Spans, want) {
		tt.Errorf("%q: spans %+v, want %+v", b[0].Text, b[0].Spans, want)
	}
	const h = gofastcore.DisplayHidden
	if want := []gofastcore.Span{{Start: 3, End: 4, Display: h}}; b[1].Text != "one two" || !reflect.DeepEqual(b[1].Spans, want) || b[1].Display != h {
		tt.Errorf("%q: spans %+v, display %v, want %+v", b[1].Text, b[1].Spans, b[1].Display, want)
	}
	if got := b[1].DisplayedText(h); got != "onetwo" {
		tt.Errorf("without its hidden text %q is %q", b[1].Text, got)
	}
	// The bold is a span of its own, with no white space at its ends.
	want := []gofastcore.Span{{Start: 7, End: 14, Display: h}, {Start: 8, End: 14, Style: gofastcore.StyleBold}}
	if b[2].Text != "Closing hidden." || !reflect.DeepEqual(b[2].Spans, want) || b[2].Display != h {
		tt.Errorf("%q: spans %+v, display %v, want %+v", b[2].Text, b[2].Spans, b[2].Display, want)
	}
	if got := b[2].DisplayedText(h); got != "Closing." {
		tt.Errorf("without its hidden text %q is %q", b[2].Text, got)
	}
}

// Next line and the line and paragraph separators are line ends, written
// as line feeds, as the other go-fast libraries read them.
func TestWordOtherLineEnds(tt *testing.T) {
	data := wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "one\u2028two\u2029three\u0085four \u00e9"}}})
	doc := mustExtract(tt, data, nil)
	if got, want := doc.Parts[0].Blocks[0].Text, "one\ntwo\nthree\nfour \u00e9"; got != want {
		tt.Errorf("%q, want %q", got, want)
	}
}

// A line break in hidden text is hidden, and the space shown before it
// stays: the text without the hidden content is the text Word shows.
func TestWordHiddenLineBreak(tt *testing.T) {
	hidden := t.Sprm(0x083C, 1)
	const h = gofastcore.DisplayHidden
	for _, narrow := range []bool{false, true} {
		data := wordFileOf(t.DocFile{Narrow: narrow, Main: []t.DocPara{
			{Text: "four \x0bfive.", Runs: []t.DocRun{{Len: 5}, {Len: 1, Chpx: hidden}, {Len: 5}}},
			{Text: "one \x0btwo three.", Runs: []t.DocRun{{Len: 4}, {Len: 4, Chpx: hidden}, {Len: 7}}},
		}})
		b := mustExtract(tt, data, nil).Parts[0].Blocks
		if len(b) != 2 {
			tt.Fatalf("%d blocks", len(b))
		}
		for i, want := range []struct {
			text, shown string
			span        gofastcore.Span
		}{
			{"four \nfive.", "four five.", gofastcore.Span{Start: 5, End: 6, Display: h}},
			{"one \ntwo three.", "one  three.", gofastcore.Span{Start: 4, End: 8, Display: h}},
		} {
			if b[i].Text != want.text || !reflect.DeepEqual(b[i].Spans, []gofastcore.Span{want.span}) || b[i].DisplayedText(h) != want.shown {
				tt.Errorf("narrow %v: %q, spans %+v, shown %q; want %q, %+v, %q", narrow, b[i].Text, b[i].Spans, b[i].DisplayedText(h), want.text, want.span, want.shown)
			}
		}
	}
}

// The paragraphs of a footnote are the lines of one block, joined with
// their spans and with what the file declares of them (go-fast-core's
// blocktext.Lines). A paragraph hidden whole is hidden with its line
// break, so that the text without it has no empty line.
func TestWordFootnoteLinesKeepSpansAndHiddenText(tt *testing.T) {
	bold, hidden := t.Sprm(0x0835, 1), t.Sprm(0x083C, 1)
	const h = gofastcore.DisplayHidden
	data := wordFileOf(t.DocFile{
		Main: []t.DocPara{{Text: "A claim.\x02"}},
		Footnotes: [][]t.DocPara{{
			{Text: "\x02 One."},
			{Text: "Two.", Runs: []t.DocRun{{Len: 4, Chpx: hidden}}},
			{Text: "Three and bold.", Runs: []t.DocRun{{Len: 10}, {Len: 4, Chpx: bold}, {Len: 1}}},
		}},
	})
	note := func(o *gofastcore.Options) gofastcore.Block {
		for _, b := range mustExtract(tt, data, o).Parts[0].Blocks {
			if b.Kind == gofastcore.KindFootnote {
				return b
			}
		}
		tt.Fatal("no footnote")
		return gofastcore.Block{}
	}
	// Without spans asked for, what is hidden is still declared.
	b := note(nil)
	if want := []gofastcore.Span{{Start: 4, End: 9, Display: h}}; b.Text != "One.\nTwo.\nThree and bold." || !reflect.DeepEqual(b.Spans, want) || b.Display != h {
		tt.Errorf("%q: spans %+v, display %v, want %+v", b.Text, b.Spans, b.Display, want)
	}
	if got := b.DisplayedText(h); got != "One.\nThree and bold." {
		tt.Errorf("without its hidden text: %q", got)
	}
	b = note(&gofastcore.Options{Spans: true})
	if want := []gofastcore.Span{{Start: 4, End: 9, Display: h}, {Start: 20, End: 24, Style: gofastcore.StyleBold}}; !reflect.DeepEqual(b.Spans, want) {
		tt.Errorf("spans %+v, want %+v", b.Spans, want)
	}
}

// Spans give the formatting a run or its character style sets, as
// go-fast-ooxml gives a .docx file's: what a paragraph's style gives
// every run (bold, italic, underline, strike-through, super- and
// subscript) is no span. Hidden text is declared whatever sets it.
func TestWordParagraphStyleFormattingIsNoSpan(tt *testing.T) {
	bold := func(v byte) []byte { return t.Sprm(0x0835, v) }
	styles := append(append([]t.DocStyle{}, docStyles...),
		t.DocStyle{Name: "Bold Italic", Base: 0, Chpx: t.Cat(bold(1), t.Sprm(0x0836, 1), t.Sprm(0x2A48, 1))},
		t.DocStyle{Name: "Hidden", Base: 0, Chpx: t.Sprm(0x083C, 1)})
	data := wordFileOf(t.DocFile{Styles: styles, Main: []t.DocPara{
		// Nothing of its own; bold the opposite of the style's; bold as
		// the style has it; bold on; the character style Strong.
		{Text: "aaaa bbbb cccc dddd eeee", Style: 8, Runs: []t.DocRun{
			{Len: 5}, {Len: 5, Chpx: bold(0x81)}, {Len: 5, Chpx: bold(0x80)}, {Len: 5, Chpx: bold(1)}, {Len: 4, Chpx: t.Sprm(0x4A30, 6, 0)}}},
		{Text: "Hidden by its style.", Style: 9},
	}})
	b := mustExtract(tt, data, &gofastcore.Options{Spans: true}).Parts[0].Blocks
	if len(b) != 2 {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := []gofastcore.Span{{Start: 15, End: 24, Style: gofastcore.StyleBold}}; !reflect.DeepEqual(b[0].Spans, want) {
		tt.Errorf("%q: spans %+v, want %+v", b[0].Text, b[0].Spans, want)
	}
	const h = gofastcore.DisplayHidden
	if b[1].Display != h || b[1].DisplayedText(h) != "" {
		tt.Errorf("%q: display %v, spans %+v", b[1].Text, b[1].Display, b[1].Spans)
	}
}
