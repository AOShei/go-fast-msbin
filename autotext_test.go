package gofastmsbin_test

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A template's AutoText (its glossary document, [MS-DOC] FibBase.pnNext)
// is read as the body is read into the stored part, its blocks marked
// stored building_block with the item's name, and gallery autoTxt for
// a named AutoText item, as go-fast-ooxml gives a .dotx file's building
// blocks. A formatted AutoCorrect item has no gallery; an item with no
// text gives nothing.
func TestTemplateAutoText(tt *testing.T) {
	g := t.DocFile{
		Main: []t.DocPara{
			{Text: "Yours sincerely,"}, {Text: "A. Author"}, // 0..27
			{Text: "Confidential"}, // 27..40
			{Text: ""},             // 40..41
			{Text: "(c) 2003"},     // 41..50
		},
		GlossaryNames: []string{"Closing", "Stamp", "Empty", "copyright"},
		GlossaryKinds: []byte{0, 0, 0, 0x0A},
		GlossaryCPs:   []int{0, 27, 40, 41, 50, 51},
	}
	data := cfbtest.Compound(t.Template(t.WordStreams(g)))
	doc := mustExtract(tt, data, nil)
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		tt.Fatalf("parts: %+v", doc.Parts)
	}
	var got []string
	for _, b := range doc.Parts[1].Blocks {
		got = append(got, fmt.Sprintf("%s %q %s %s %s", b.Kind, b.Text, b.Attrs[gofastcore.AttrStored], b.Attrs[gofastcore.AttrName], b.Attrs[gofastcore.AttrGallery]))
	}
	want := []string{
		`paragraph "Yours sincerely," building_block Closing autoTxt`,
		`paragraph "A. Author" building_block Closing autoTxt`,
		`paragraph "Confidential" building_block Stamp autoTxt`,
		`paragraph "(c) 2003" building_block copyright `,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(doc.Parts[0].Blocks) != 0 {
		tt.Errorf("the body: %+v", doc.Parts[0].Blocks)
	}
	// The glossary document alone, opened as a document, is not a
	// template's: its text is its body, and nothing is stored.
	doc = mustExtract(tt, cfbtest.Compound(t.WordStreams(g)), nil)
	if len(doc.Parts) != 1 || len(doc.Parts[0].Blocks) != 4 {
		tt.Errorf("the glossary alone: %+v", doc.Parts)
	}
}
