package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A cell's text is what the cell holds, white space at its ends included
// (D21): from the shared strings, a LABEL record and a formula's string
// result; a cell of white space alone is not empty; through a format whose
// text section pads the text, the padding is not kept at the ends and the
// text's own white space is.
func TestCellTextEnds(tt *testing.T) {
	sst := t.SST(t.Plain("  au bord  ", " ", "\tx\n", "plain")...)
	data := book([][]byte{sst}, t.Sheet{Name: "Ends", Records: [][]byte{
		t.Dimensions(3, 4),
		t.LabelSST(0, 0, xfGeneral, 0), t.LabelSST(0, 1, xfGeneral, 1), t.LabelSST(0, 2, xfGeneral, 2), t.LabelSST(0, 3, xfGeneral, 3),
		t.Label(1, 0, xfGeneral, "  a label "), t.FormulaString(1, 1, xfGeneral, " made "), t.LabelSST(1, 2, xfAccounting, 0), t.LabelSST(1, 3, xfAccounting, 3),
		t.LabelSST(2, 0, xfQuoted, 1), t.Label(2, 1, xfGeneral, "\u00a0nbsp\u00a0"),
	}})
	for _, opts := range []*gofastcore.Options{nil, {Cells: true}} {
		doc := mustExtract(tt, data, opts)
		want := [][]string{
			{"  au bord  ", " ", "\tx\n", "plain"},
			{"  a label ", " made ", "  au bord  ", "plain"},
			{"< >", "\u00a0nbsp\u00a0", "", ""},
		}
		if got := rows(tt, &doc.Parts[0]); !reflect.DeepEqual(got, want) {
			tt.Errorf("cells:\n%q\nwant\n%q", got, want)
		}
		if err := doc.Validate(); err != nil {
			tt.Error(err)
		}
	}
}
