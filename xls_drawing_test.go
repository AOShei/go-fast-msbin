package gofastmsbin_test

import (
	"fmt"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// describe gives the blocks of a part in a line each: kind, place, what
// is declared of its display, and its text or its rows.
func describe(part *gofastcore.Part) []string {
	var out []string
	for _, b := range part.Blocks {
		line := fmt.Sprintf("%s %s", b.Kind, b.Loc.Range)
		if b.Display != 0 {
			line += " " + b.Display.String()
		}
		switch {
		case b.Table != nil:
			var rows []string
			for _, r := range b.Table.Rows {
				rows = append(rows, strings.Join(r, "|"))
			}
			line += " " + b.Attrs[gofastcore.AttrChart] + " " + strings.Join(rows, "/")
		case b.Image != nil:
			line += fmt.Sprintf(" %s %s %dx%d %q", b.Image.ID, b.Image.MIME, b.Image.Width, b.Image.Height, b.Text)
		default:
			line += " " + b.Text
		}
		out = append(out, line)
	}
	return out
}

// What floats over a sheet is read at the cell it is anchored to: text
// boxes, pictures and charts.
func TestShapesPicturesAndCharts(tt *testing.T) {
	links := [][]byte{t.SupBookSelf(2), t.ExternSheet([3]uint16{0, 0, 0}), t.DrawingGroup(t.PNG(3, 2), t.PNG(5, 4))}
	// A chart of two series whose data is cells of the sheet, and one of
	// a series that only the chart keeps.
	linked := t.Chart([][]byte{
		t.ChartSeries("Sales", t.PtgArea3d(0, 1, 3, 1, 1), t.PtgArea3d(0, 1, 3, 0, 0)),
		t.ChartSeries("Costs", t.PtgArea3d(0, 1, 3, 2, 2), t.PtgArea3d(0, 1, 3, 0, 0)),
		t.ChartType(0x1017, t.U16(0, 150, 0), true),
		t.ChartTitle("Money", 1), t.ChartTitle("Year", 3), t.ChartTitle("Thousands", 2),
	})
	kept := t.Chart([][]byte{
		t.ChartSeries("Kept", nil, nil),
		t.ChartType(0x1019, t.U16(0, 50, 0), false), // a pie with a hole
	}, t.ChartCache(1, t.Number(0, 0, 0, 1.5), t.Number(1, 0, 0, 2.5)), t.ChartCache(2, t.Label(0, 0, 0, "a"), t.Label(1, 0, 0, "b")))
	sheet := [][]byte{
		t.Label(0, 0, xfGeneral, "Year"), t.Label(0, 1, xfGeneral, "Sales"), t.Label(0, 2, xfGeneral, "Costs"),
		t.RKInt(1, 0, xfGeneral, 2001, false), t.Number(1, 1, xfTwo, 10), t.Number(1, 2, xfTwo, 4),
		t.RKInt(2, 0, xfGeneral, 2002, false), t.Number(2, 1, xfTwo, 12.5), t.Number(2, 2, xfTwo, 5),
		t.RKInt(3, 0, xfGeneral, 2003, false), t.Number(3, 1, xfTwo, 15), t.Number(3, 2, xfTwo, 6),
		// A text box at F2, with two paragraphs.
		t.MsoDrawing(t.ArtShape(1, 5, 1)), t.Obj(6, 1), t.TextObject("A text box\n\nsecond paragraph"),
		// A picture at F6, with alternative text; a hidden one at G6.
		t.MsoDrawing(t.ArtShape(2, 5, 5, t.ArtProp{ID: 0x0104, Value: 2}, t.ArtProp{ID: 0x0381, Text: "A red dot"})), t.Obj(8, 2),
		t.MsoDrawing(t.ArtShape(3, 6, 5, t.ArtProp{ID: 0x0104, Value: 1}, t.ArtProp{ID: 0x03BF, Value: 0x00020002})), t.Obj(8, 3),
		// The charts at F10 and F20.
		t.MsoDrawing(t.ArtShape(4, 5, 9)), t.Obj(5, 4), linked,
		t.MsoDrawing(t.ArtShape(5, 5, 19)), t.Obj(5, 5), kept,
		// WordArt at A30: its text is a property of the shape.
		t.MsoDrawing(t.ArtShape(6, 0, 29, t.ArtProp{ID: 0x00C0, Text: "Curved words"})), t.Obj(30, 6),
	}
	data := book(links, t.Sheet{Name: "Data", Records: sheet}, t.Sheet{Name: "A chart", Kind: 2, Records: [][]byte{}})
	doc := mustExtract(tt, data, nil)
	want := []string{
		"table A1:C4  Year|Sales|Costs/2001|10.00|4.00/2002|12.50|5.00/2003|15.00|6.00",
		"paragraph F2 A text box",
		"paragraph F2 second paragraph",
		`image F6 image2.png image/png 5x4 "A red dot"`,
		`image G6 hidden image1.png image/png 3x2 ""`,
		"caption F10 Money",
		"table F10 bar3d |Sales|Costs/2001|10.00|4.00/2002|12.50|5.00/2003|15.00|6.00",
		"table F20 doughnut |Kept/a|1.5/b|2.5",
		"paragraph A30 Curved words",
	}
	if got := describe(&doc.Parts[0]); !reflect.DeepEqual(got, want) {
		tt.Errorf("blocks:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindTable && b.Attrs[gofastcore.AttrRole] == gofastcore.RoleChart && b.Loc.Range == "F10" {
			if b.Attrs[gofastcore.AttrAxisX] != "Year" || b.Attrs[gofastcore.AttrAxisY] != "Thousands" || b.Table.HeaderRows != 1 {
				tt.Errorf("the chart's attributes: %v", b.Attrs)
			}
			// Each column says which cells it is taken from.
			var got []string
			for _, l := range b.Table.ColLocs {
				got = append(got, l.Range)
			}
			if want := []string{"Data!$A$2:$A$4", "Data!$B$2:$B$4", "Data!$C$2:$C$4"}; !reflect.DeepEqual(got, want) {
				tt.Errorf("col_locs %q, want %q", got, want)
			}
		}
		if b.Kind == gofastcore.KindTable && b.Loc.Range == "F20" && b.Table.ColLocs != nil {
			tt.Errorf("a chart that keeps its own data: col_locs %+v", b.Table.ColLocs)
		}
		if b.Image != nil && b.Image.Data != nil {
			tt.Error("the bytes of a picture were given without being asked for")
		}
	}
	// With ImagesData the bytes of each picture; with ImagesNone no
	// picture, and the sheet says nothing of them.
	doc = mustExtract(tt, data, &gofastcore.Options{Images: gofastcore.ImagesData})
	n := 0
	for _, b := range doc.Parts[0].Blocks {
		if b.Image != nil {
			n++
			if !strings.HasPrefix(string(b.Image.Data), "\x89PNG") {
				tt.Errorf("%s: %d bytes that are not a PNG file", b.Image.ID, len(b.Image.Data))
			}
		}
	}
	doc = mustExtract(tt, data, &gofastcore.Options{Images: gofastcore.ImagesNone})
	for _, b := range doc.Parts[0].Blocks {
		if b.Image != nil {
			tt.Error("a picture with ImagesNone")
		}
	}
	if n != 2 {
		tt.Errorf("%d pictures with their bytes", n)
	}
}

// A chart whose categories are several columns of cells (or, where its
// points run along rows, several rows) has categories in levels: a
// column of the table for each, the outermost first, as go-fast-ooxml
// gives the levels of an .xlsx file's chart. An outer level's label is
// on its first point only, as the cells have it.
func TestChartCategoryLevels(tt *testing.T) {
	links := [][]byte{t.SupBookSelf(2), t.ExternSheet([3]uint16{0, 0, 0})}
	// Down: years in A, quarters in B, values in C, rows 2 to 5.
	down := t.Chart([][]byte{
		t.ChartSeries("Sales", t.PtgArea3d(0, 1, 4, 2, 2), t.PtgArea3d(0, 1, 4, 0, 1)),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
	})
	// Along: years in row 8, quarters in row 9, values in row 10,
	// columns B to E.
	along := t.Chart([][]byte{
		t.ChartSeries("Costs", t.PtgArea3d(0, 9, 9, 1, 4), t.PtgArea3d(0, 7, 8, 1, 4)),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
	})
	// Seventeen columns of categories, rows 13 and 14: the innermost
	// sixteen are kept.
	var wide [][]byte
	for r, prefix := range []string{"L", "M"} {
		for c := uint16(0); c < 17; c++ {
			wide = append(wide, t.Label(uint16(12+r), c, xfGeneral, prefix+strconv.Itoa(int(c))))
		}
		wide = append(wide, t.Number(uint16(12+r), 17, xfGeneral, float64(r+1)))
	}
	deep := t.Chart([][]byte{
		t.ChartSeries("Deep", t.PtgArea3d(0, 12, 13, 17, 17), t.PtgArea3d(0, 12, 13, 0, 16)),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
	})
	sheet := [][]byte{
		t.Label(1, 0, xfGeneral, "2001"), t.Label(1, 1, xfGeneral, "Q1"), t.Number(1, 2, xfGeneral, 10),
		t.Label(2, 1, xfGeneral, "Q2"), t.Number(2, 2, xfGeneral, 11),
		t.Label(3, 0, xfGeneral, "2002"), t.Label(3, 1, xfGeneral, "Q1"), t.Number(3, 2, xfGeneral, 12),
		t.Label(4, 1, xfGeneral, "Q2"), t.Number(4, 2, xfGeneral, 13),

		t.Label(7, 1, xfGeneral, "2001"), t.Label(7, 3, xfGeneral, "2002"),
		t.Label(8, 1, xfGeneral, "Q1"), t.Label(8, 2, xfGeneral, "Q2"), t.Label(8, 3, xfGeneral, "Q1"), t.Label(8, 4, xfGeneral, "Q2"),
		t.Number(9, 1, xfGeneral, 4), t.Number(9, 2, xfGeneral, 5), t.Number(9, 3, xfGeneral, 6), t.Number(9, 4, xfGeneral, 7),
	}
	sheet = append(sheet, wide...)
	sheet = append(sheet,
		t.MsoDrawing(t.ArtShape(1, 20, 0)), t.Obj(5, 1), down,
		t.MsoDrawing(t.ArtShape(2, 20, 20)), t.Obj(5, 2), along,
		t.MsoDrawing(t.ArtShape(3, 20, 40)), t.Obj(5, 3), deep,
	)
	doc := mustExtract(tt, book(links, t.Sheet{Name: "Data", Records: sheet}), nil)
	var charts [][][]string
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrRole] == gofastcore.RoleChart {
			charts = append(charts, b.Table.Rows)
		}
	}
	quarters := [][]string{{"", "", "%s"}, {"2001", "Q1", "%d"}, {"", "Q2", "%d"}, {"2002", "Q1", "%d"}, {"", "Q2", "%d"}}
	want := func(name string, first int) [][]string {
		var out [][]string
		for i, row := range quarters {
			cell := name
			if i > 0 {
				cell = strconv.Itoa(first + i - 1)
			}
			out = append(out, []string{row[0], row[1], cell})
		}
		return out
	}
	if len(charts) != 3 {
		tt.Fatalf("%d charts", len(charts))
	}
	if !reflect.DeepEqual(charts[0], want("Sales", 10)) {
		tt.Errorf("categories down columns: %q", charts[0])
	}
	if !reflect.DeepEqual(charts[1], want("Costs", 4)) {
		tt.Errorf("categories along rows: %q", charts[1])
	}
	var first, second []string
	for c := 1; c < 17; c++ {
		first, second = append(first, "L"+strconv.Itoa(c)), append(second, "M"+strconv.Itoa(c))
	}
	if want := [][]string{append(make([]string, 16), "Deep"), append(first, "1"), append(second, "2")}; !reflect.DeepEqual(charts[2], want) {
		tt.Errorf("seventeen levels: %q", charts[2])
	}
	if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok || w.Message != "levels of chart categories past 16 were not read (1 level)" {
		tt.Errorf("warnings: %+v", doc.Parts[0].Warnings)
	}
}

// An object embedded in a workbook stands on the sheet whose Obj record
// names its storage, at the cell its shape is anchored to.
func TestWorkbookObjectSheet(tt *testing.T) {
	fmla := make([]byte, 5)
	pict := t.Cat(t.U16(0x0009, uint16(2+len(fmla)+4), uint16(len(fmla))), fmla, t.U32(0x0000ABCD))
	obj := t.Rec(0x005D, t.Cat(t.U16(0x0015, 0x0012, 8, 7, 0x6011), make([]byte, 12), pict, t.U16(0, 0))...)
	links := [][]byte{t.DrawingGroup()}
	sheet := [][]byte{t.Label(0, 0, xfGeneral, "Data"), t.MsoDrawing(t.ArtShape(7, 3, 4)), obj}
	stream := t.Workbook(append(append([][]byte(nil), styles...), links...), t.Sheet{Name: "First", Records: [][]byte{t.Label(0, 0, xfGeneral, "x")}}, t.Sheet{Name: "Second", Records: sheet})
	file := cfbtest.Compound(map[string][]byte{"Workbook": stream, "MBD0000ABCD/CONTENTS": []byte("data"), "MBD0000ABCD/\x01Ole": make([]byte, 20)})
	doc := mustExtract(tt, file, nil)
	if len(doc.Children) != 1 {
		tt.Fatalf("%d children", len(doc.Children))
	}
	if o := doc.Children[0].Source.Origin; o == nil || o.Part != 2 || o.Loc.Range != "D5" || o.Loc.Path != "MBD0000ABCD" {
		tt.Errorf("origin %+v, want sheet 2 at D5 in MBD0000ABCD", o)
	}
}
