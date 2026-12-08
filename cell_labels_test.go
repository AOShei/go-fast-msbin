package gofastmsbin_test

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A list item in a table cell keeps its label as text of the cell, even
// where the label is all the cell holds: a column of numbers, "1." to
// "3.", which Word shows. In the body, an item with only its label
// gives no block (Andrew's decision; go-fast-rtf does the same).
func TestWordCellListLabels(tt *testing.T) {
	// One list of one level, decimal, its label the number and a full
	// stop; the override 1 names it.
	lvl := t.Cat(t.U32(1), []byte{0, 0}, make([]byte, 18), []byte{0, 0, 0, 0}, t.U16(2, 0, '.'))
	lst := t.Cat(t.U16(1), t.U32(7), t.U32(0), t.U16(0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF, 0x0FFF), []byte{1, 0}, lvl)
	lfo := t.Cat(t.U32(1), t.U32(7), make([]byte, 12), make([]byte, 4))
	in := t.Sprm(0x2416, 1)
	item := t.Cat(in, t.Sprm(0x460B, 1, 0))
	// A row of two cells, the first with the flags given.
	def := func(first uint16) []byte {
		cells := make([]byte, 40)
		cells[0], cells[1] = byte(first), byte(first>>8)
		body := t.Cat([]byte{2}, t.U16(0, 100, 200), cells)
		return t.Cat(in, t.Sprm(0x2417, 1), t.Sprm(0xD608), t.U16(uint16(len(body)+1)), body)
	}
	row := func(main []t.DocPara, name string, first uint16) []t.DocPara {
		return append(main, t.DocPara{Mark: 7, Papx: item}, t.DocPara{Text: name, Mark: 7, Papx: in}, t.DocPara{Mark: 7, Papx: def(first)})
	}
	var main []t.DocPara
	for _, name := range []string{"Apples", "Pears", ""} {
		main = row(main, name, 0)
	}
	main = append(main, t.DocPara{Text: "After.", Papx: t.Sprm(0x460B, 1, 0)}, t.DocPara{Papx: t.Sprm(0x460B, 1, 0)}, t.DocPara{Text: "End."})
	doc := mustExtract(tt, wordFileOf(t.DocFile{Lists: lst, ListOverrides: lfo, Main: main}), nil)
	b := doc.Parts[0].Blocks
	if len(b) != 3 || b[0].Table == nil {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := [][]string{{"1.", "Apples"}, {"2.", "Pears"}, {"3.", ""}}; !reflect.DeepEqual(b[0].Table.Rows, want) {
		tt.Errorf("rows %q, want %q", b[0].Table.Rows, want)
	}
	// After the table the list goes on; the item with no text counts
	// in it and gives no block.
	if b[1].Kind != gofastcore.KindListItem || b[1].Marker != "4." || b[1].Text != "After." || b[2].Text != "End." {
		tt.Errorf("after the table: %+v", b[1:])
	}

	// A numbered column whose cells are merged down, two rows and two:
	// the item in a cell merged into the one above it is neither
	// numbered nor counted, as Word shows the column (1., 2.).
	const restart, merged = 0x0060, 0x0020
	main = nil
	for _, r := range []struct {
		name  string
		first uint16
	}{{"Apples", restart}, {"", merged}, {"Pears", restart}, {"", merged}} {
		main = row(main, r.name, r.first)
	}
	doc = mustExtract(tt, wordFileOf(t.DocFile{Lists: lst, ListOverrides: lfo, Main: main}), nil)
	b = doc.Parts[0].Blocks
	if len(b) != 1 || b[0].Table == nil {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := [][]string{{"1.", "Apples"}, {"", ""}, {"2.", "Pears"}, {"", ""}}; !reflect.DeepEqual(b[0].Table.Rows, want) {
		tt.Errorf("merged: rows %q, want %q", b[0].Table.Rows, want)
	}
	if len(b[0].Table.Merges) != 2 {
		tt.Errorf("merges: %+v", b[0].Table.Merges)
	}
}

// A paragraph of a list of bullets in a table cell of a document of Word
// 6 or 95 keeps its bullet as text of the cell, in front of its text or
// alone, as a Word 97 cell's list items keep their labels. A numbered
// paragraph has no number in this version (word6list.go).
func TestWord6CellBullets(tt *testing.T) {
	anld := make([]byte, 52)
	anld[0], anld[1], anld[6], anld[7], anld[20] = 255, 1, 0xFF, 0xFF, 'o'
	bullet := t.Cat([]byte{13, 11, 12, byte(len(anld))}, anld)
	text := "Kiwi\x07Apples\x07\x07\x07Pears\x07\x07After.\r\rEnd.\r"
	b := word6(tt, t.Word6Doc{Lid: 0x0409, Text: text, Paras: []t.Word6Para{
		{Len: 5, Papx: bullet}, {Len: 7}, {Len: 1}, // a bullet with text; the row's end
		{Len: 1, Papx: bullet}, {Len: 6}, {Len: 1}, // a bullet alone
		{Len: 7, Papx: bullet}, {Len: 1, Papx: bullet}, // in the body: with text, and alone
	}}, nil)
	if len(b) != 3 || b[0].Table == nil {
		tt.Fatalf("blocks: %+v", b)
	}
	if want := [][]string{{"o Kiwi", "Apples"}, {"o", "Pears"}}; !reflect.DeepEqual(b[0].Table.Rows, want) {
		tt.Errorf("rows %q, want %q", b[0].Table.Rows, want)
	}
	if b[1].Kind != gofastcore.KindListItem || b[1].Marker != "o" || b[1].Text != "After." || b[2].Text != "End." {
		tt.Errorf("after the table: %+v", b[1:])
	}
}
