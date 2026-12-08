package gofastmsbin_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The records of pivot caches, for the tests of them.
func sxDB(id, records, fields, total uint16) []byte {
	return t.Rec(0x00C6, t.Cat(t.U32(uint32(records)), t.U16(id, 0x0021, 0, fields, total, records, 1, 0xFFFF))...)
}

func sxFDB(flags, group, catm uint16, name string) []byte {
	return t.Rec(0x00C7, t.Cat(t.U16(flags, 0, 0, 0, group, 0, catm), t.Str(name))...)
}

func sxString(s string) []byte { return t.Rec(0x00CD, t.Str(s)...) }
func sxNum(v float64) []byte {
	return t.Rec(0x00C9, t.U32(uint32(math.Float64bits(v)), uint32(math.Float64bits(v)>>32))...)
}
func sxDtr(y, m uint16, d, h, mi, s byte) []byte {
	return t.Rec(0x00CE, t.Cat(t.U16(y, m), []byte{d, h, mi, s})...)
}

// dconRef is a DConRef record: a range on a sheet of the workbook
// ("\x02" and its name) or of another file.
func dconRef(file string) []byte {
	return t.Rec(0x0051, t.Cat(t.U16(0, 99), []byte{0, 4}, t.U16(uint16(len(file))), []byte{0}, []byte(file))...)
}

// A pivot cache whose source is gone (another workbook, a sheet the
// workbook no longer has) is a table of the stored part, stored
// pivot_cache, its fields' names as the header row and a row for each
// record, as go-fast-ooxml gives a .xlsx file's; one fed from another
// workbook counts once in input.external_reference. One whose source is
// a range of the workbook gives nothing: its records repeat cells.
func TestPivotCachesWhoseSourceIsGone(tt *testing.T) {
	// The cache 1: from another workbook. Region and Month have their
	// values listed and named by number in SXDBB; Amount is given in
	// each record.
	cache1 := t.Cat(
		sxDB(1, 3, 3, 4),
		sxFDB(0x0001, 0, 2, "Region"), t.Rec(0x01BB, t.U16(1)...), sxString("North"), sxString("South"),
		sxFDB(0x0001, 0, 2, "Month"), t.Rec(0x01BB, t.U16(1)...), sxDtr(2008, 6, 1, 0, 0, 0), sxDtr(1900, 1, 0, 14, 29, 1),
		sxFDB(0x0020, 0, 0, "Amount"), t.Rec(0x01BB, t.U16(1)...),
		// A grouping field: its group names come first, and records do
		// not give it.
		sxFDB(0x0010, 1, 0, "Months2"), t.Rec(0x01BB, t.U16(1)...), sxString("Jun"),
		t.Rec(0x00D8, 0, 0), sxNum(1), sxNum(2), sxNum(1),
		t.Rec(0x00C8, 0, 0), sxNum(12.5),
		t.Rec(0x00C8, 1, 1), sxNum(1e6),
		t.Rec(0x00C8, 1, 0), sxNum(0.1),
		t.EOF())
	// The cache 2: from a sheet the workbook does not have, keeping no
	// records: the values each field takes, a column each.
	cache2 := t.Cat(sxDB(2, 0, 2, 2),
		sxFDB(0x0001, 0, 2, "Name"), sxString("a"), sxString("b"),
		sxFDB(0x0001, 0, 1, "Flag"), t.Rec(0x00CA, t.U16(1)...),
		t.EOF())
	// The cache 3: from a sheet of the workbook.
	cache3 := t.Cat(sxDB(3, 1, 1, 1), sxFDB(0x0001, 0, 1, "X"), sxString("x"), t.Rec(0x00C8, 0), t.EOF())
	globals := [][]byte{
		t.Rec(0x00D5, t.U16(1)...), t.Rec(0x00E3, t.U16(1)...), dconRef("\x01[Other.xls]Data"),
		t.Rec(0x00D5, t.U16(2)...), t.Rec(0x00E3, t.U16(1)...), dconRef("\x02Gone"),
		t.Rec(0x00D5, t.U16(3)...), t.Rec(0x00E3, t.U16(1)...), dconRef("\x02S"),
	}
	streams := map[string][]byte{
		"Workbook":        t.Workbook(append(append([][]byte(nil), styles...), globals...), t.Sheet{Name: "S", Records: [][]byte{t.Label(0, 0, xfGeneral, "x")}}),
		"_SX_DB_CUR/0001": cache1, "_SX_DB_CUR/0002": cache2, "_SX_DB_CUR/0003": cache3,
	}
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	last := doc.Parts[len(doc.Parts)-1]
	if last.Kind != gofastcore.PartStored {
		tt.Fatalf("parts: %+v", doc.Parts)
	}
	var got []string
	for _, b := range last.Blocks {
		if b.Table != nil && b.Attrs[gofastcore.AttrStored] == gofastcore.StoredPivotCache {
			got = append(got, fmt.Sprintf("%q header=%d", b.Table.Rows, b.Table.HeaderRows))
		}
	}
	want := []string{
		`[["Region" "Month" "Amount" "Months2"] ["North" "2008-06-01" "12.5" ""] ["South" "1899-12-31T14:29:01" "1000000" ""] ["South" "2008-06-01" "0.1" ""]] header=1`,
		`[["Name" "Flag"] ["a" "TRUE"] ["b" ""]] header=1`,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok || w.Message != gofastcore.ExternalReferenceMessage(1, "") {
		tt.Errorf("external reference: %+v", doc.Warnings)
	}
}
