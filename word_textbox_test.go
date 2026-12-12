package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A text box of the headers' story that no shape of a header or footer
// holds is not given: nothing in the file says which header or footer,
// or which section's, it belongs to. It is counted in
// input.unread_content; a text box of the main text that no shape holds
// is given after the text, as before.
func TestUnanchoredHeaderTextBox(tt *testing.T) {
	box := func(n uint32) t.ArtProp { return t.ArtProp{ID: 0x0080, Value: n << 16} }
	group := t.ArtContainer(0xF000, t.Art(0, 0, 0xF006, make([]byte, 16)...))
	drawing := func(shapes ...[]byte) []byte {
		return t.ArtContainer(0xF002, t.ArtContainer(0xF003, append([][]byte{wordShape(1, true)}, shapes...)...))
	}
	data := wordFileOf(t.DocFile{
		Main:         []t.DocPara{{Text: "Body text."}},
		Header:       []t.DocPara{{Text: "Top line"}},
		Drawing:      t.Cat(group, []byte{0}, drawing(wordShape(10, false, box(1))), []byte{1}, drawing(wordShape(21, false, box(1)))),
		TextBoxes:    [][]t.DocPara{{{Text: "body box"}}},
		HdrTextBoxes: [][]t.DocPara{{{Text: "Header box text"}}, {{Text: ""}}},
	})
	doc := mustExtract(tt, data, nil)
	var texts []string
	for _, b := range doc.Parts[0].Blocks {
		texts = append(texts, b.Text)
	}
	if strings.Join(texts, "|") != "Top line|Body text.|body box" {
		tt.Errorf("blocks %q", texts)
	}
	w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
	if !ok || !strings.Contains(w.Message, "1 text box of the headers and footers that no header or footer holds") {
		tt.Errorf("warnings %+v", doc.Warnings)
	}
}
