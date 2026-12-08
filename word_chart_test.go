package gofastmsbin_test

import (
	"context"
	"io"
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A Microsoft Graph chart embedded in a Word document (EMBED
// MSGraph.Chart.8) is read in place from its datasheet, as on a slide:
// its table follows the paragraph where its picture stands, and it is no
// embedded file. Another object stays one.
func TestWordGraphChart(tt *testing.T) {
	label := func(row, col uint16, text string) []byte {
		return t.Rec(0x0004, t.Cat(t.U16(row, col), []byte{0, 0, 0, byte(len(text)), 0}, []byte(text))...)
	}
	number := func(row, col uint16, v float64) []byte {
		return t.Rec(0x0003, t.Cat(t.U16(row, col), []byte{0, 0, 0}, t.F64(v))...)
	}
	graph := t.Workbook(nil, t.Sheet{Name: "Graph", Kind: 2, Records: [][]byte{
		label(0, 1, "2001"), label(0, 2, "2002"),
		label(1, 0, "East"), number(1, 1, 10), number(1, 2, 12.5),
		t.Rec(0x1002, make([]byte, 16)...), t.Rec(0x1033),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
		t.Rec(0x1034),
	}})
	para := func(before, code string, id uint32) t.DocPara {
		object := t.Cat(t.Sprm(0x6A03, byte(id), byte(id>>8), byte(id>>16), byte(id>>24)), t.Sprm(0x080A, 1))
		picture := t.Cat(t.Sprm(0x0855, 1), t.Sprm(0x6A03, 0, 0, 0, 0))
		code = "\x13 " + code + " "
		return t.DocPara{Text: before + code + "\x14\x01\x15.",
			Runs: []t.DocRun{{Len: len(before) + len(code)}, {Len: 1, Chpx: object}, {Len: 1, Chpx: picture}, {Len: 2}}}
	}
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{
		para("Sales: ", "EMBED MSGraph.Chart.8", 2001),
		para("A sheet: ", "EMBED Excel.Sheet.8", 2002),
	}})
	streams["ObjectPool/_2001/Workbook"] = graph
	streams["ObjectPool/_2002/Workbook"] = t.Cat(t.BOF(0x0005), t.EOF())
	var handed []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		handed = append(handed, name)
		return nil, gofastcore.ErrUnsupported
	}}
	doc := mustExtract(tt, cfbtest.Compound(streams), opts)
	wantLines(tt, "blocks", lines(&doc.Parts[0]), []string{
		"paragraph Sales: .", "note:field EMBED MSGraph.Chart.8", "table |East/2001|10/2002|12.5",
		"paragraph A sheet: .", "note:field EMBED Excel.Sheet.8",
	})
	if len(handed) != 1 || handed[0] != "_2002.xls" {
		tt.Errorf("handed on: %v", handed)
	}
}

// A Graph chart in a Word document whose series name cells of its data
// sheet: each column's cells are in the object's workbook stream, which
// its place names.
func TestWordGraphChartRanges(tt *testing.T) {
	links := [][]byte{t.SupBookSelf(1), t.ExternSheet([3]uint16{0, 0, 0}), t.DrawingGroup()}
	chartStream := t.Chart([][]byte{
		t.ChartSeries("Sales", t.PtgArea3d(0, 1, 2, 1, 1), t.PtgArea3d(0, 1, 2, 0, 0)),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
	})
	graph := t.Workbook(links, t.Sheet{Name: "Data", Records: [][]byte{
		t.Label(0, 0, xfGeneral, "Year"), t.Label(0, 1, xfGeneral, "Sales"),
		t.RKInt(1, 0, xfGeneral, 2001, false), t.Number(1, 1, xfTwo, 10),
		t.RKInt(2, 0, xfGeneral, 2002, false), t.Number(2, 1, xfTwo, 12.5),
		t.MsoDrawing(t.ArtShape(1, 3, 1)), t.Obj(5, 1), chartStream,
	}})
	object := t.Cat(t.Sprm(0x6A03, 0xD1, 0x07, 0, 0), t.Sprm(0x080A, 1)) // object 2001
	picture := t.Cat(t.Sprm(0x0855, 1), t.Sprm(0x6A03, 0, 0, 0, 0))
	code := "\x13 EMBED MSGraph.Chart.8 "
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{{Text: "Sales: " + code + "\x14\x01\x15.",
		Runs: []t.DocRun{{Len: len("Sales: ") + len(code)}, {Len: 1, Chpx: object}, {Len: 1, Chpx: picture}, {Len: 2}}}}})
	streams["ObjectPool/_2001/Workbook"] = graph
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Table != nil {
			for _, l := range b.Table.ColLocs {
				got = append(got, l.Path+"|"+l.Range)
			}
		}
	}
	want := []string{"ObjectPool/_2001/Workbook|Data!$A$2:$A$3", "ObjectPool/_2001/Workbook|Data!$B$2:$B$3"}
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("col_locs %q, want %q", got, want)
	}
}
