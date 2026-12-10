package gofastmsbin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	gofastmsbin "github.com/go-fast-docs/go-fast-msbin"
)

// The embedded objects of the corpus's development files say where they
// stand: a Word document's its body and storage, a workbook's its storage,
// a presentation's the slide that shows it (most do), and that part is a
// slide.
func TestObjectOrigins(t *testing.T) {
	raw, err := os.ReadFile("testdata/corpus-dev.json")
	if err != nil {
		t.Skip("no corpus manifest")
	}
	var entries []struct{ Format, Set, Path string }
	json.Unmarshal(raw, &entries)
	counts := map[string][2]int{} // by format: children, with an origin
	for _, e := range entries {
		if e.Set != "dev" {
			continue
		}
		data, err := os.ReadFile("testdata/" + e.Path)
		if err != nil {
			continue
		}
		doc, err := gofastmsbin.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			continue
		}
		kinds := map[int]gofastcore.PartKind{}
		for _, p := range doc.Parts {
			kinds[p.Number] = p.Kind
		}
		for _, c := range doc.Children {
			n := counts[e.Format]
			n[0]++
			o := c.Source.Origin
			if o != nil {
				n[1]++
				switch e.Format {
				case "doc":
					if o.Part != 1 || !strings.HasPrefix(o.Loc.Path, "ObjectPool/") {
						t.Errorf("%s: %s: origin %+v", e.Path, c.Source.Name, o)
					}
				case "ppt":
					if kinds[o.Part] != gofastcore.PartSlide {
						t.Errorf("%s: %s: part %d is a %v", e.Path, c.Source.Name, o.Part, kinds[o.Part])
					}
				}
			}
			counts[e.Format] = n
		}
	}
	t.Logf("children, with an origin: %v", counts)
	for f, n := range counts {
		if f != "ppt" && n[1] != n[0] || f == "ppt" && n[1] < n[0]*9/10 {
			t.Errorf("%s: %d of %d children have an origin", f, n[1], n[0])
		}
	}
}
