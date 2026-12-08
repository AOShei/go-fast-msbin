package gofastmsbin_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// Word's horizontal line, a shape in the line of the text that its
// properties mark one (fHorizRule), is a thematic break in the body, as
// go-fast-ooxml and go-fast-rtf give it; in a footnote it stays what it
// was (a picture of the line where it has one).
func TestWordHorizontalLine(tt *testing.T) {
	line := func() []byte {
		blip := t.Art(0, 0x6E0, 0xF01E, t.Cat(make([]byte, 16), []byte{0xFF}, t.PNG(4, 1))...)
		shape := t.ArtContainer(0xF004, t.ArtProps(t.ArtProp{ID: 0x03BF, Value: 0x08000800}), blip)
		const header = 68
		return t.Cat(t.U32(uint32(header+len(shape))), t.U16(header), make([]byte, header-6), shape)
	}
	first, second := line(), line()
	streams := t.WordStreams(t.DocFile{
		Main:      []t.DocPara{{Text: "Above."}, {Text: "\x01", Runs: []t.DocRun{{Len: 1, Chpx: wordPictureAt(0)}}}, {Text: "Below.\x02"}},
		Footnotes: [][]t.DocPara{{{Text: "\x02 Note \x01", Runs: []t.DocRun{{Len: 7}, {Len: 1, Chpx: wordPictureAt(len(first))}}}}},
	})
	streams["Data"] = t.Cat(first, second)
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	wantLines(tt, "blocks", lines(&doc.Parts[0]), []string{"paragraph Above.", "thematic_break ", "paragraph Below.", "footnote[1] Note", "image "})
}
