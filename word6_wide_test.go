package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A file of Word 95 with the flag fExtChar holds its text in units of
// two bytes, as the Korean, Chinese and Traditional Chinese files of the
// corpus do: a unit past 0xFF is a character of two bytes of the code
// page (its high byte first), in the run's code page where that has
// such characters, else the document's; a unit below 0x100 is its byte,
// in the run's code page; a unit whose high byte is 0x10 is its low
// byte in code page 1252, as the corpus's files hold “ ” and ’. Saved
// fast (a piece table) or in full (none), it is read the same, and the
// runs and footnotes, whose places count units, fall where they should.
func TestWord6WideText(tt *testing.T) {
	western := []byte{93, 1, 0, 94, 1} // the font Times New Roman, underlined
	// "새 문서, " in the document's code page (949), "Café" and "문" in
	// a run of Times New Roman, then quotes and a footnote's reference.
	text := "\ubbf5 \ub9ae\ubcad, Caf\u00e9\ub9ae \u1093q\u1094 end.\x02\r" + "Second \u1092s.\r"
	for _, full := range []bool{false, true} {
		b := word6(tt, t.Word6Doc{Lid: 0x0409, Wide: true, Full: full, Text: text,
			Fonts: []string{"Gulim", "Times New Roman"}, FontCharsets: []byte{129, 0},
			Footnotes: []string{"\x02 Note \ub9ae\ubcad."},
			Runs:      []t.Word6Run{{Len: 6}, {Len: 5, Chpx: western}}}, &gofastcore.Options{Spans: true})
		if len(b) != 3 {
			tt.Fatalf("full %v: blocks %+v", full, b)
		}
		if want := "새 문서, Café문 “q” end."; b[0].Text != want {
			tt.Errorf("full %v: first paragraph %q, want %q", full, b[0].Text, want)
		}
		// "Café문" is underlined: units 6 to 11, bytes 12 to 20.
		if want := []gofastcore.Span{{Start: 12, End: 20, Style: gofastcore.StyleUnderline}}; !reflect.DeepEqual(b[0].Spans, want) {
			tt.Errorf("full %v: spans %+v, want %+v", full, b[0].Spans, want)
		}
		if want := uint32(22); b[0].Loc.CharsLength != want {
			tt.Errorf("full %v: first paragraph covers %d characters, want %d", full, b[0].Loc.CharsLength, want)
		}
		if b[1].Kind != gofastcore.KindFootnote || b[1].Text != "Note 문서." {
			tt.Errorf("full %v: footnote %+v", full, b[1])
		}
		if b[2].Text != "Second ’s." || b[2].Loc.Chars != 22 {
			tt.Errorf("full %v: second paragraph %q at %d", full, b[2].Text, b[2].Loc.Chars)
		}
	}
}

// In a wide file, the units of a run in a symbol font are its codes, and
// the code of a field is decoded in the document's code page.
func TestWord6WideSymbolsAndFields(tt *testing.T) {
	text := "Angle a. \x13 HYPERLINK \"http://x.example/\ub9ae\" \x14link\x15\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Wide: true, Text: text,
		Fonts: []string{"Gulim", "Symbol"}, FontCharsets: []byte{129, 2},
		Runs: []t.Word6Run{{Len: 6}, {Len: 1, Chpx: []byte{93, 1, 0}}}}, &gofastcore.Options{Spans: true})
	if len(b) != 1 || b[0].Text != "Angle α. link" {
		tt.Fatalf("blocks %+v", b)
	}
	if len(b[0].Spans) != 1 || b[0].Spans[0].Href != "http://x.example/문" {
		tt.Errorf("spans %+v", b[0].Spans)
	}
}
