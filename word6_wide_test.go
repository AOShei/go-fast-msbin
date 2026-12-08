package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A file of Word 95 with the flag fExtChar holds its text in UTF-16,
// in pieces as Word 97's: its characters past ASCII, and a pair of
// surrogates, are read as they are, and the runs and footnotes, whose
// places count characters, fall where they should.
func TestWord6WideText(tt *testing.T) {
	underline6 := []byte{94, 1}
	text := "Caf\u00e9, \u2018quoted\u2019, \u03a9mega \U0001F600 end.\x02\r" + "Second \u00e9t\u00e9.\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Wide: true, Text: text, Footnotes: []string{"\x02 Note \u00e0 la fin."},
		Runs: []t.Word6Run{{Len: 6}, {Len: 8, Chpx: underline6}}}, &gofastcore.Options{Spans: true})
	if len(b) != 3 {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := "Caf\u00e9, \u2018quoted\u2019, \u03a9mega \U0001F600 end."; b[0].Text != want {
		tt.Errorf("first paragraph %q, want %q", b[0].Text, want)
	}
	// "\u2018quoted\u2019" is underlined: characters 6 to 14, bytes 7 to 19.
	if want := []gofastcore.Span{{Start: 7, End: 19, Style: gofastcore.StyleUnderline}}; !reflect.DeepEqual(b[0].Spans, want) {
		tt.Errorf("spans %+v, want %+v", b[0].Spans, want)
	}
	if b[1].Kind != gofastcore.KindFootnote || b[1].Text != "Note \u00e0 la fin." {
		tt.Errorf("footnote %+v", b[1])
	}
	if b[2].Text != "Second \u00e9t\u00e9." {
		tt.Errorf("second paragraph %q", b[2].Text)
	}
}
