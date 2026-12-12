package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A run of Word 6 or 95 in a symbol font (Symbol, Wingdings and the
// others go-fast-core knows) is read as its codes, as Word 97's is: in
// the text, in text a tracked change removed, and with or without other
// formatting. A code the font has no character for is U+FFFD, counted
// in text.unmapped_glyphs.
func TestWord6SymbolFonts(tt *testing.T) {
	symbolFont := []byte{93, 1, 0}
	text := "Angle a and b.\rGone a here \x80.\r"
	d := t.Word6Doc{Lid: 0x0409, Text: text, Fonts: []string{"Times New Roman", "Symbol"}, FontCharsets: []byte{0, 2},
		Runs: []t.Word6Run{{Len: 6}, {Len: 1, Chpx: symbolFont}, {Len: 5}, {Len: 1, Chpx: t.Cat(symbolFont, []byte{85, 1})}, {Len: 2},
			{Len: 5}, {Len: 1, Chpx: t.Cat(symbolFont, removed6)}, {Len: 6}, {Len: 1, Chpx: symbolFont}}}
	for _, spans := range []bool{false, true} {
		doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), &gofastcore.Options{Spans: spans})
		b := doc.Parts[0].Blocks
		if len(b) != 3 || b[0].Text != "Angle α and β." || b[1].Text != "Gone  here \uFFFD." || b[2].Text != "α" ||
			b[2].Attrs[gofastcore.AttrNoteType] != gofastcore.NoteDeletion {
			tt.Fatalf("spans %v: blocks %+v", spans, b)
		}
		if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); !ok || !strings.HasPrefix(w.Message, "1 characters of a symbol font") {
			tt.Errorf("spans %v: warnings %+v", spans, doc.Parts[0].Warnings)
		}
	}
}

// The marks of a hyphen that does not break (0x1E) and of an optional
// hyphen (0x1F) are U+2011 and U+00AD, as in Word 97, in a file of
// bytes and in a wide one.
func TestWord6Hyphens(tt *testing.T) {
	for _, wide := range []bool{false, true} {
		b := word6(tt, t.Word6Doc{Lid: 0x0409, Wide: wide, Text: "non\x1ebreaking soft\x1fhyphen.\r"}, nil)
		if len(b) != 1 || b[0].Text != "non\u2011breaking soft\u00adhyphen." {
			tt.Errorf("wide %v: blocks %+v", wide, b)
		}
	}
}

// Text after the last paragraph mark of a story records its location,
// and is followed by what follows a paragraph: the text a tracked change
// removed from it, which records the same location, and its notes.
func TestWord6TextAfterLastMark(tt *testing.T) {
	text := "First.\rTrailing gone text\x02"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Footnotes: []string{"\x02 The note."},
		Runs: []t.Word6Run{{Len: 16}, {Len: 5, Chpx: removed6}}}, nil)
	if len(b) != 4 {
		tt.Fatalf("blocks %+v", b)
	}
	if b[1].Text != "Trailing text" || b[1].Loc.Chars != 7 || b[1].Loc.CharsLength != 19 {
		tt.Errorf("trailing text %q at %d, %d characters", b[1].Text, b[1].Loc.Chars, b[1].Loc.CharsLength)
	}
	if b[2].Text != "gone" || b[2].Loc.Chars != 7 || b[2].Loc.CharsLength != 19 {
		tt.Errorf("removed text %q at %d, %d characters", b[2].Text, b[2].Loc.Chars, b[2].Loc.CharsLength)
	}
	if b[3].Kind != gofastcore.KindFootnote || b[3].Text != "The note." {
		tt.Errorf("footnote %+v", b[3])
	}
}

// Text a tracked change removed from a paragraph of Word 6 or 95 records
// the paragraph's characters, as in Word 97.
func TestWord6RemovedTextLoc(tt *testing.T) {
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: "First.\rKept gone. Kept.\r",
		Runs: []t.Word6Run{{Len: 12}, {Len: 5, Chpx: removed6}}}, nil)
	if len(b) != 3 || b[2].Text != "gone." || b[2].Loc.Chars != 7 || b[2].Loc.CharsLength != 17 {
		tt.Errorf("blocks %+v", b)
	}
}
