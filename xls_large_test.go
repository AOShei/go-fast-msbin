package gofastmsbin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-msbin"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A region of cells is one table, however large: go-fast is not a
// chunker, and nothing is cut into pieces by its size (it was cut past
// 1,048,576 cells into runs of rows that continued one another). What
// bounds it is the number of cells a workbook may hold and the text
// budget: past either, the rows that fit are kept, the table ends there,
// and limit.exceeded says so.
func TestLargeRegionIsOneTable(tt *testing.T) {
	if testing.Short() || underRace {
		tt.Skip("builds a workbook of 1.1 million cells")
	}
	const rows, cols = 65536, 17 // 1,114,112 cells: over the old cut
	records := make([][]byte, 0, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			records = append(records, t.RKInt(uint16(r), uint16(c), xfGeneral, int32(r%100), false))
		}
	}
	data := book(nil, t.Sheet{Name: "Data", Records: records})
	extract := func(e gofastmsbin.Extractor, o gofastcore.Options) *gofastcore.Document {
		doc, err := e.Extract(context.Background(), strings.NewReader(string(data)), int64(len(data)), &o)
		if err != nil {
			tt.Fatal(err)
		}
		return doc
	}
	tables := func(doc *gofastcore.Document) []*gofastcore.Block {
		var out []*gofastcore.Block
		for i := range doc.Parts[0].Blocks {
			if b := &doc.Parts[0].Blocks[i]; b.Kind == gofastcore.KindTable {
				out = append(out, b)
			}
		}
		return out
	}
	doc := extract(gofastmsbin.Extractor{}, gofastcore.Options{})
	if ts := tables(doc); len(ts) != 1 || len(ts[0].Table.Rows) != rows || ts[0].Loc.Range != "A1:Q65536" || ts[0].Continued {
		tt.Fatalf("%d tables", len(ts))
	}
	if _, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); ok {
		tt.Errorf("a limit said: %+v", doc.Parts[0].Warnings)
	}
	// The bounds truncate: one table of the rows that fit, and the
	// limit said.
	for _, c := range []struct {
		name string
		e    gofastmsbin.Extractor
		o    gofastcore.Options
		want string
	}{
		{"cells", gofastmsbin.Extractor{MaxCells: 170_000}, gofastcore.Options{}, "the limit on the number of cells was reached"},
		{"text", gofastmsbin.Extractor{}, gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 4 << 20}}, "the limit on text (Limits.MaxTextBytes) was reached"},
	} {
		doc := extract(c.e, c.o)
		ts := tables(doc)
		if len(ts) != 1 || len(ts[0].Table.Rows) == 0 || len(ts[0].Table.Rows) >= rows || ts[0].Continued {
			tt.Errorf("%s: %d tables", c.name, len(ts))
			continue
		}
		if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok || !strings.HasPrefix(w.Message, c.want) {
			tt.Errorf("%s: %+v", c.name, doc.Parts[0].Warnings)
		}
		if err := doc.Validate(); err != nil {
			tt.Errorf("%s: %v", c.name, err)
		}
	}
}
