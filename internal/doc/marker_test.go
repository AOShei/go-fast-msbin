package doc

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
)

// A list item keeps its label where its paragraph becomes text of
// another block: a line of a note, a header or a text box (joinLines), or
// text of a table cell (cellText), as go-fast-ooxml keeps it (a bullet, then the text).
// A footnote's marker is its number, not a label, and is left out.
func TestListLabelsInJoinedText(tt *testing.T) {
	blocks := []gofastcore.Block{
		{Kind: gofastcore.KindParagraph, Text: "Intro"},
		{Kind: gofastcore.KindListItem, Text: "First", Marker: "1."},
		{Kind: gofastcore.KindListItem, Text: "Second", Marker: "\u2022"},
		{Kind: gofastcore.KindFootnote, Text: "A note", Marker: "3"},
	}
	var l blocktext.Lines
	text, _, _, _ := joinLines(&l, blocks)
	if want := "Intro\n1. First\n\u2022 Second\nA note"; text != want {
		tt.Errorf("joined: %q, want %q", text, want)
	}
	for i, want := range []string{"Intro", "1. First", "\u2022 Second", "A note"} {
		if got := cellText(&blocks[i]); got != want {
			tt.Errorf("cell %d: %q, want %q", i, got, want)
		}
	}
}
