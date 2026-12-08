package ppt

import (
	"testing"

	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
	"github.com/go-fast-docs/go-fast-msbin/internal/officeart"
)

// FuzzRecords reads any records of a slide: the shapes of its drawing
// with their text, the styles of the text, the outline's texts the shapes
// name, a master's styles, numbered paragraphs, and what a slide says of
// its header and footer. Whatever the records, what is read stays within
// them.
func FuzzRecords(f *testing.F) {
	style := t.PPTStyle([]t.PPTParaRun{{Count: 4, Bullet: 1, Char: '*', Font: 1}, {Count: 20, Level: 1, Font: -1}},
		[]t.PPTCharRun{{Count: 10, Font: 0, Sym: 1, Ext: 1}, {Count: 14, Font: -1, Sym: -1}})
	text := t.PPTText(1, "One\rTwo of them, and a link", style, t.PPTField(0x0FD8, 3))
	drawing := t.PPTShapes(
		t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
		t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: text}.Bytes(),
		t.PPTShape{Top: 700, Left: 100, Right: 900, Bottom: 900, Text: t.PPTTextBytes(4, "bytes")}.Bytes(),
		t.PPTShape{Top: 150, Left: 5000, Right: 5600, Bottom: 450, Props: []t.ArtProp{{ID: 0x0104, Value: 1}, {ID: 0x0105, Text: "a.png"}, {ID: 0x0106, Value: 9}}}.Bytes(),
		t.PPTShape{Data: t.PPTLink(1, 4, 0, 3)}.Bytes(),
		t.PPTGroup(
			t.PPTShape{Group: &[4]int32{0, 0, 100, 100}, Props: []t.ArtProp{{ID: 0x039F, Value: 1}}},
			t.PPTShape{Child: &[4]int32{0, 0, 50, 50}, Text: t.PPTText(4, "cell")},
			t.PPTShape{Child: &[4]int32{50, 0, 100, 50}, Text: t.PPTText(4, "cell")},
		),
	)
	outline := t.Cat(t.PPTText(0, "The title"), t.PPTText(1, "Body\rmore"))
	master := t.PPTMasterStyle(1, t.PPTParaRun{Bullet: 1, Char: '-', Font: 0}, t.PPTParaRun{Level: 1, Font: -1})
	numbers := t.PPTAutoNumbers([3]int{1, -1, 0}, [3]int{0, 3, 2})
	heads := t.PPTContainer(0x0FD9, 0, t.PPTHeadFootAtom(0x2D), t.PPTCString(0, "March"), t.PPTCString(2, "Footer"))
	f.Add(drawing[8:], outline, master[8:], numbers, heads)
	f.Fuzz(func(tt *testing.T, drawing, outline, master, numbers, heads []byte) {
		s := &slideReader{d: &Deck{}, ref: &slideRef{outline: outline}}
		for _, it := range s.shapes(drawing) {
			for _, p := range it.paras {
				if len(p.text) > len(drawing)*4+len(outline)*4 {
					tt.Fatalf("a paragraph of %d bytes from %d bytes of records", len(p.text), len(drawing)+len(outline))
				}
			}
		}
		for kind := 0; kind < 9; kind++ {
			base := masterStyles(master, kind, nil)
			masterStyles(master, kind, base)
		}
		runs, rest := paraStyles(numbers, 1<<10)
		if len(runs) > 1<<16 || len(rest) > len(numbers) {
			tt.Fatalf("%d runs of paragraphs, %d bytes left of %d", len(runs), len(rest), len(numbers))
		}
		charRuns(rest, 1<<10)
		autos(numbers)
		if r, _, ok := officeart.Next(heads); ok {
			readHeadFoot(r)
		}
	})
}
