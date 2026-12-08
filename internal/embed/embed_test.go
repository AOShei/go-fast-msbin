package embed

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A storage whose name holds a control character, C1 among them, gives
// no place: go-fast-core's Validate allows none in a string. Found by
// FuzzExtract (U+0080 in a storage's name).
func TestOriginPathControl(tt *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"_989232967", true},
		{"Olé", true},
		{"_\x01", false},
		{"_\x7f", false},
		{"_\u0080", false},
		{"_\u009f", false},
		{"_\xff", false},
	} {
		var res Result
		res.add(Object{Path: []string{"ObjectPool", c.name}}, listed("object", "", 1))
		if got := res.Children[0].Source.Origin != nil; got != c.want {
			tt.Errorf("%q: place %v, want %v", c.name, got, c.want)
		}
		doc := gofastcore.New("doc")
		doc.Parts = []gofastcore.Part{{Kind: gofastcore.PartBody, Number: 1,
			Blocks: []gofastcore.Block{{Kind: gofastcore.KindParagraph, Text: "Text."}}}}
		doc.Children = res.Children
		if err := doc.Validate(); err != nil {
			tt.Errorf("%q: %v", c.name, err)
		}
	}
}
