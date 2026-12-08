package gofastmsbin_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A paragraph's style name says what it is, read by go-fast-core's
// KindOfStyle as in every library: LibreOffice's Heading 10 is a heading
// (clamped to 6, its level said), its escaped names read the same
// ("Preformatted_20_Text" is code), and an empty paragraph of the
// Horizontal Line style in the body is a thematic break (one with text is
// a paragraph).
func TestWordStyleKinds(tt *testing.T) {
	styles := append(append([]t.DocStyle(nil), docStyles...),
		t.DocStyle{Name: "Heading 10", Base: 0},
		t.DocStyle{Name: "Preformatted_20_Text", Base: 0},
		t.DocStyle{Name: "Horizontal Line", Base: 0},
	)
	n := uint16(len(docStyles))
	doc := mustExtract(tt, wordFileOf(t.DocFile{Styles: styles, Main: []t.DocPara{
		{Text: "Deep", Style: n},
		{Text: "x := 1", Style: n + 1},
		{Text: "Above"},
		{Text: "", Style: n + 2},
		{Text: "Below"},
		{Text: "A line with words", Style: n + 2},
	}}), nil)
	wantLines(tt, "styles", lines(&doc.Parts[0]), []string{
		"heading6 Deep", "code x := 1", "paragraph Above", "thematic_break ", "paragraph Below", "paragraph A line with words",
	})
	if b := doc.Parts[0].Blocks[0]; b.Attrs[gofastcore.AttrLevel] != "10" {
		tt.Errorf("level: %+v", b.Attrs)
	}
}
