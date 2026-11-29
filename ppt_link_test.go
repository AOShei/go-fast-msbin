package gofastmsbin_test

import (
	"testing"

	"github.com/AOShei/go-fast-core"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
)

// A link of a paragraph whose text cleaning changes (a ligature written
// as its letters) is still a span of the text, and a link the file
// keeps in two pieces that lead to the same place is one span.
func TestLinkInTextThatCleaningChanges(tt *testing.T) {
	text := "The o\ufb03ce is over there, look"
	n := len([]rune(text))
	deck := pptDeck{
		doc: [][]byte{
			t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"))),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, "https://example.com/there")),
		},
		slides: []pptSlide{{}, {
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, text,
				t.PPTStyle([]t.PPTParaRun{{Count: n + 1, Font: -1}}, []t.PPTCharRun{{Count: n + 1, Font: 0, Sym: -1}}),
				t.PPTLink(7, 4, 17, 19), t.PPTLink(7, 4, 19, 22))}.Bytes()},
		}},
	}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Spans: true})
	b := doc.Parts[1].Blocks[0]
	if b.Text != "The office is over there, look" {
		tt.Errorf("text: %q", b.Text)
	}
	if len(b.Spans) != 1 || b.Spans[0].Href != "https://example.com/there" || b.Text[b.Spans[0].Start:b.Spans[0].End] != "there" {
		tt.Errorf("spans: %+v", b.Spans)
	}
}

// A title of several paragraphs is one heading on several lines. Its
// lines are joined with their spans (go-fast-core's blocktext.Lines),
// and the slide's name is the whole title.
func TestTitleOfSeveralParagraphs(tt *testing.T) {
	text := "A title\rwith a link\rin three"
	deck := pptDeck{
		doc: [][]byte{
			t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"))),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, "https://example.com/there")),
		},
		slides: []pptSlide{{
			outline: t.PPTText(0, text, t.PPTLink(7, 4, 15, 19)),
			shapes:  [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
		}},
	}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Spans: true})
	p := &doc.Parts[0]
	if p.Name != "A title with a link in three" || len(p.Blocks) != 1 {
		tt.Fatalf("name %q, %d blocks", p.Name, len(p.Blocks))
	}
	b := p.Blocks[0]
	if b.Kind != gofastcore.KindHeading || b.Text != "A title\nwith a link\nin three" {
		tt.Errorf("%s %q", b.Kind, b.Text)
	}
	if len(b.Spans) != 1 || b.Spans[0].Href != "https://example.com/there" || b.Text[b.Spans[0].Start:b.Spans[0].End] != "link" {
		tt.Errorf("spans: %+v", b.Spans)
	}
}
