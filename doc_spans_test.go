package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/AOShei/go-fast-core"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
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
