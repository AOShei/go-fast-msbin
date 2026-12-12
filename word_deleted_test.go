package gofastmsbin_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// withFonts gives the streams of a Word 97 document a font table
// (SttbfFfn, the 16th pair of an offset and a length of the file
// information block's), of fonts with the given names.
func withFonts(streams map[string][]byte, names ...string) map[string][]byte {
	tbl := "1Table"
	if _, ok := streams[tbl]; !ok {
		tbl = "0Table"
	}
	var ffns []byte
	for _, n := range names {
		ffn := make([]byte, 39)
		for _, r := range n {
			ffn = append(ffn, byte(r), 0)
		}
		ffn = append(ffn, 0, 0)
		ffns = append(append(ffns, byte(len(ffn))), ffn...)
	}
	sttb := append([]byte{byte(len(names)), 0, 0, 0}, ffns...)
	at := len(streams[tbl])
	streams[tbl] = append(append([]byte(nil), streams[tbl]...), sttb...)
	wd := append([]byte(nil), streams["WordDocument"]...)
	off := 154 + 15*8
	le32 := func(b []byte, v uint32) { b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24) }
	le32(wd[off:], uint32(at))
	le32(wd[off+4:], uint32(len(sttb)))
	streams["WordDocument"] = wd
	return streams
}

// Text a tracked change removed from a Word 97 document is read as the
// text of a paragraph is: a symbol (sprmCSymbol) it removed is in the
// note of the text removed, not in the paragraph; a run of it in a
// symbol font is read as the font's codes; a character past the Basic
// Multilingual Plane (a pair of surrogates) is kept; and the marks of
// hyphens are U+2011 and U+00AD.
func TestDeletedTextReadAsText(tt *testing.T) {
	del := t.Sprm(0x0800, 1)
	symbolFont := t.Sprm(0x4A4F, 1, 0)
	sym := t.Cat(t.Sprm(0x0855, 1), t.Sprm(0x6A09, 0, 0, 0x41, 0), del) // the character A of the font 0
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{
		{Text: "Kept ( kept.", Runs: []t.DocRun{{Len: 5}, {Len: 1, Chpx: sym}, {Len: 6}}},
		{Text: "Angle a gone.", Runs: []t.DocRun{{Len: 6}, {Len: 1, Chpx: t.Cat(symbolFont, del)}, {Len: 6}}},
		{Text: "Keep \U0001F600\U00020BB7 kept.", Runs: []t.DocRun{{Len: 5}, {Len: 4, Chpx: del}, {Len: 6}}},
		{Text: "Keep non\x1ebreaking soft\x1fhyphen.", Runs: []t.DocRun{{Len: 5}, {Len: 25, Chpx: del}}},
	}})
	doc := mustExtract(tt, cfbtest.Compound(withFonts(streams, "Times New Roman", "Symbol")), nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		got = append(got, b.Kind.String()+": "+b.Text)
	}
	want := []string{
		"paragraph: Kept  kept.", "note: A",
		"paragraph: Angle  gone.", "note: \u03b1",
		"paragraph: Keep  kept.", "note: \U0001F600\U00020BB7",
		"paragraph: Keep", "note: non\u2011breaking soft\u00adhyphen.",
	}
	if len(got) != len(want) {
		tt.Fatalf("blocks %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			tt.Errorf("block %d: %q, want %q", i, got[i], want[i])
		}
	}
}

// The code of a Word 97 field keeps every character: those past U+D7FF,
// a pair of surrogates as the character it stands for, and those from
// U+E000 to U+FFFF, in a link's address and in the note of a code.
func TestFieldCodeKeepsAllCharacters(tt *testing.T) {
	data := wordFileOf(t.DocFile{Main: []t.DocPara{
		{Text: "See \x13 HYPERLINK \"https://example.com/caf\u00e9/\uff21\uff22/\U0001F600\" \x14the site\x15 and \x13 REF \uff33\uff45\uff43\uff11 \\h \x14ref\x15."},
	}})
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks
	if len(b) != 2 || len(b[0].Spans) != 1 {
		tt.Fatalf("blocks %+v", b)
	}
	if want := "https://example.com/caf\u00e9/\uff21\uff22/\U0001F600"; b[0].Spans[0].Href != want {
		tt.Errorf("link %q, want %q", b[0].Spans[0].Href, want)
	}
	if want := "REF \uff33\uff45\uff43\uff11 \\h"; b[1].Text != want {
		tt.Errorf("code %q, want %q", b[1].Text, want)
	}
}
