package gofastmsbin_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A symbol inserted in a Word document (sprmCSymbol) stands at a
// character 0x28, "(", which Word does not always mark special
// (sprmCFSpec); Word and LibreOffice read the symbol either way, and so
// does this library. A "(" without a symbol stays one.
func TestWordSymbolWithoutSpecialMark(tt *testing.T) {
	// The symbol: the font (0, no symbol font here: the character is a
	// letter of it) and the character.
	sym := t.Sprm(0x6A09, 0, 0, 0x41, 0)
	text := "x ( y (z)"
	doc := mustExtract(tt, wordFileOf(t.DocFile{Main: []t.DocPara{{Text: text,
		Runs: []t.DocRun{{Len: 2}, {Len: 1, Chpx: sym}, {Len: 6}}}}}), nil)
	if got := doc.Parts[0].Blocks[0].Text; got != "x A y (z)" {
		tt.Errorf("Word 97: %q", got)
	}
}

// Word 6 and 95 keep an inserted symbol as Word 97 does, in their own
// coding (sprmCSymbol, number 74: a length, the font's number and the
// character in one byte): "(" with the symbol of the Symbol font 0xB3 is
// U+2265 (greater than or equal); one in a font that is not a symbol
// font is the character in the code page.
func TestWord6Symbols(tt *testing.T) {
	text := "at ( 90% and ( 10 (ok)\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Fonts: []string{"Times New Roman", "Symbol"},
		Runs: []t.Word6Run{{Len: 3}, {Len: 1, Chpx: []byte{74, 3, 1, 0, 0xB3}}, {Len: 9}, {Len: 1, Chpx: []byte{74, 3, 0, 0, 0xB1}}, {Len: 9}}}, nil)
	if len(b) == 0 || b[0].Text != "at \u2265 90% and \u00b1 10 (ok)" {
		tt.Errorf("%+v", b)
	}
	// With spans, the same text.
	b = word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Fonts: []string{"Times New Roman", "Symbol"},
		Runs: []t.Word6Run{{Len: 3}, {Len: 1, Chpx: []byte{74, 3, 1, 0, 0xB3}}, {Len: 9}, {Len: 1, Chpx: []byte{74, 3, 0, 0, 0xB1}}, {Len: 9}}}, &gofastcore.Options{Spans: true})
	if len(b) == 0 || b[0].Text != "at \u2265 90% and \u00b1 10 (ok)" {
		tt.Errorf("with spans: %+v", b)
	}
}
