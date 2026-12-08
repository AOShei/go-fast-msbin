package gofastmsbin_test

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The messages of a data validation, of any kind, are attribute notes at
// the cells it is for, as go-fast-ooxml gives a .xlsx file's: one for
// each of the input message's title and text and the error message's
// title and text, the attribute's name (promptTitle, prompt, errorTitle,
// error) in "attribute", the ranges in Loc.Range. A message on a cell of
// a table follows that table.
func TestValidationMessages(tt *testing.T) {
	recs := [][]byte{
		t.MulRK(0, 0, xfGeneral, 1, 2, 3), t.MulRK(1, 0, xfGeneral, 4, 5, 6),
		// Whole numbers, with all four texts, for B2 and A1:A2.
		t.DV(1, [4]string{"Count", "Not a count", "Type a whole number.", "Whole numbers only."}, [4]uint16{1, 1, 1, 1}, [4]uint16{0, 1, 0, 0}),
		// A list with a prompt only; and a rule with no text.
		t.DVList([][4]uint16{{0, 0, 2, 2}}, []string{"yes", "no"}, nil, false),
		t.DV(3, [4]string{"", "", "Pick one.", ""}, [4]uint16{0, 0, 2, 2}),
		t.DV(1, [4]string{}, [4]uint16{0, 0, 1, 1}),
	}
	doc := mustExtract(tt, book(nil, t.Sheet{Name: "S", Records: recs}), nil)
	var got []string
	for i, b := range doc.Parts[0].Blocks {
		switch {
		case b.Kind == gofastcore.KindTable:
			got = append(got, fmt.Sprintf("%d table", i))
		case b.Kind == gofastcore.KindNote:
			got = append(got, fmt.Sprintf("%d %s %s %s %q", i, b.Attrs[gofastcore.AttrNoteType], b.Attrs["attribute"], b.Loc.Range, b.Text))
		}
	}
	want := []string{
		"0 table",
		`1 attribute promptTitle B2 A1:A2 "Count"`,
		`2 attribute prompt B2 A1:A2 "Type a whole number."`,
		`3 attribute errorTitle B2 A1:A2 "Not a count"`,
		`4 attribute error B2 A1:A2 "Whole numbers only."`,
		`5 choices  C1 "yes\nno"`,
		`6 attribute prompt C1 "Pick one."`,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
