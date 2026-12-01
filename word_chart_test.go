package gofastmsbin_test

import (
	"context"
	"io"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/cfb/cfbtest"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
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
