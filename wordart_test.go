package gofastmsbin_test

import (
	"testing"

	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The text of a WordArt shape (gtextUNICODE) is the shape's text in a
// Word document, as in a workbook or a presentation: a paragraph after
// the one it is anchored in, and a header's line where the shape is in a
// header (a watermark is one).
func TestWordArtInWord(tt *testing.T) {
	word := func(id uint32, text string) []byte {
		return wordShape(id, false, t.ArtProp{ID: 0x00C0, Text: text})
	}
	drawing := func(shapes ...[]byte) []byte {
		return t.ArtContainer(0xF002, t.ArtContainer(0xF003, append([][]byte{wordShape(1, true)}, shapes...)...))
	}
	special := t.Sprm(0x0855, 1)
	data := wordFileOf(t.DocFile{
		Main:       []t.DocPara{{Text: "Body \x08 text.", Runs: []t.DocRun{{Len: 5}, {Len: 1, Chpx: special}, {Len: 6}}}},
		Header:     []t.DocPara{{Text: "\x08", Runs: []t.DocRun{{Len: 1, Chpx: special}}}},
		Drawing:    t.Cat(t.ArtContainer(0xF000), []byte{0}, drawing(word(10, "Curved\nwords")), []byte{1}, drawing(word(20, "DRAFT"))),
		Anchors:    []t.DocAnchor{{CP: 5, Shape: 10}},
		HdrAnchors: []t.DocAnchor{{CP: 0, Shape: 20}},
	})
	doc := mustExtract(tt, data, nil)
	wantLines(tt, "blocks", lines(&doc.Parts[0]), []string{"header DRAFT", "paragraph Body text.", "paragraph Curved", "paragraph words"})
}
