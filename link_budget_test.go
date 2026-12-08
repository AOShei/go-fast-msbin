package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The target of a link counts against the text a document may hold each
// time it is written, once for each span, as go-fast-core asks and as
// go-fast-ooxml counts it: a short text linked again and again to a long
// address is cut off where the addresses fill the budget, and the cut is
// said. Without the targets, the text alone would fit.
func TestLinkTargetsAreCharged(tt *testing.T) {
	long := "https://example.com/" + strings.Repeat("a", 2000)
	const paras = 20
	// Twenty short paragraphs on a slide, each linked to the long
	// address: some 400 bytes of text, 40,000 of targets.
	var text string
	var links [][]byte
	for i := 0; i < paras; i++ {
		if i > 0 {
			text += "\r"
		}
		from := len([]rune(text))
		text += "link"
		links = append(links, t.PPTLink(7, 4, uint32(from), uint32(from+4)))
	}
	n := len([]rune(text)) + 1
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"))),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, long))},
		slides: []pptSlide{{shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, text,
			append([][]byte{t.PPTStyle([]t.PPTParaRun{{Count: n, Font: -1}}, []t.PPTCharRun{{Count: n, Font: 0, Sym: -1}})}, links...)...)}.Bytes()}, layout: 1}},
	}
	// Word: twenty paragraphs, each a HYPERLINK field to the address.
	var main []t.DocPara
	for i := 0; i < paras; i++ {
		main = append(main, t.DocPara{Text: "\x13 HYPERLINK \"" + long + "\" \x14link\x15"})
	}
	word := wordFileOf(t.DocFile{Main: main})
	for _, c := range []struct {
		name string
		data []byte
	}{{"presentation", deck.bytes()}, {"Word", word}} {
		opts := func(limit int64) *gofastcore.Options {
			return &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}}
		}
		// With room for all, every link.
		doc := mustExtract(tt, c.data, opts(1<<20))
		if got := countLinks(doc); got != paras {
			tt.Errorf("%s: %d links with room for all", c.name, got)
		}
		// Room for the text many times over, not for the targets.
		doc = mustExtract(tt, c.data, opts(10_000))
		if got := countLinks(doc); got >= paras || got == 0 {
			tt.Errorf("%s: %d links in 10,000 bytes", c.name, got)
		}
		if _, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok {
			tt.Errorf("%s: the cut is not said: %+v", c.name, doc.Parts[0].Warnings)
		}
	}
}

func countLinks(doc *gofastcore.Document) int {
	n := 0
	for _, b := range doc.Parts[0].Blocks {
		for _, sp := range b.Spans {
			if sp.Href != "" {
				n++
			}
		}
	}
	return n
}
