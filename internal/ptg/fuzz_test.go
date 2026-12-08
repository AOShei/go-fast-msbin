package ptg

import (
	"testing"
	"unicode/utf8"

	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// fuzzBook is a workbook with what formulas name: names, sheets, links
// of each kind and references to sheets through them.
var fuzzBook = &Book{
	Names:  []string{"Total", "Rate"},
	Sheets: []string{"Data", "Sheet two", "Q1"},
	Links: []Link{
		{Kind: LinkSelf},
		{Kind: LinkBook, Book: 1, Sheets: []string{"Other"}, Names: []ExternName{{Name: "Far"}, {Name: "Local", Sheet: 1}}},
		{Kind: LinkAddin, Names: []ExternName{{Name: "ADDIN.FN"}}},
		{Kind: LinkOther},
		{Kind: LinkSame, Names: []ExternName{{Name: "Here"}}},
	},
	XTI: []XTI{{Link: 0, First: 0, Last: 0}, {Link: 0, First: 0, Last: 2}, {Link: 1, First: 0, Last: 0}, {Link: 2, First: -2, Last: -2},
		{Link: 3, First: 0, Last: 0}, {Link: 4, First: 0, Last: 0}, {Link: -1, First: 5, Last: 9}},
	CodePage: 1252,
}

// FuzzFormula turns any tokens into the text of a formula, or says it
// cannot: it never panics, the text it gives is UTF-8, and it is the same
// whether the book was prepared (Book.Prepare) or not. biff5 reads
// the tokens as those of Excel 5 and 95.
func FuzzFormula(f *testing.F) {
	seeds := [][]byte{
		t.Cat(t.PtgInt(1), t.PtgNum(2.5), t.PtgOp(0x03)),
		t.Cat(t.PtgRef(0, 0, true, true), t.PtgRef(4, 2, false, false), t.PtgOp(0x05), t.PtgOp(0x15)),
		t.Cat(t.PtgArea(0, 9, 0, 0), t.PtgAttrSum()),
		t.Cat(t.PtgStr(`say "hi"`), t.PtgStr("\u00e9"), t.PtgOp(0x08)),
		t.Cat(t.PtgRef3d(0, 4, 1), t.PtgArea3d(1, 0, 1, 0, 1), t.PtgFuncVar(2, 4)),
		t.Cat(t.PtgRef3d(2, 2, 2), t.PtgNameX(2, 1), t.PtgOp(0x03), t.PtgNameX(3, 1), t.PtgOp(0x03)),
		t.Cat(t.PtgName(1), t.PtgNameX(5, 1), t.PtgOp(0x04)),
		t.Cat(t.PtgBool(true), t.PtgInt(1), t.PtgInt(2), t.PtgFuncVar(3, 1)),
		t.Cat(t.PtgInt(9), t.PtgFunc(15)),
		t.Cat(t.PtgArea(0, 0xFFFF, 1, 2), t.PtgArea(3, 5, 0, 0xFF), t.PtgFuncVar(2, 4)),
		t.Cat(t.PtgRefN(-1, 0, true, true), t.PtgInt(2), t.PtgOp(0x05)),
		t.Cat(t.PtgArea(0, 1, 0, 0), t.PtgArray(), t.PtgOp(0x05)),
		t.Cat(t.PtgStr("calc.exe"), t.PtgFuncVar(1, 110)),
		t.PtgExp(3, 0),
		t.Cat(t.PtgInt(1), t.PtgFunc(9999)),
	}
	array := t.Cat([]byte{1, 1, 0}, []byte{1}, t.F64(1), []byte{2}, t.Str("x"))
	for _, s := range seeds {
		f.Add(s, array, false)
	}
	f.Add(t.Cat(t.PtgRef5(1, 2, true, false), t.PtgArea5(0, 3, 0, 1), t.PtgStr5("caf\xe9"), t.PtgRef3d5(0, 1, 2, 3)), []byte{}, true)
	f.Fuzz(func(tt *testing.T, rgce, extra []byte, biff5 bool) {
		book := *fuzzBook
		book.BIFF5 = biff5
		ExpOf(rgce)
		text, ok := Formula(rgce, extra, &book, Place{Row: 3, Col: 2})
		if ok && !utf8.ValidString(text) {
			tt.Errorf("a formula that is not UTF-8: %q", text)
		}
		if !ok && text != "" {
			tt.Errorf("text %q for a formula that cannot be read back", text)
		}
		// What Prepare makes ready changes nothing of the text.
		prepared := book
		prepared.Prepare()
		if again, ok2 := Formula(rgce, extra, &prepared, Place{Row: 3, Col: 2}); again != text || ok2 != ok {
			tt.Errorf("prepared, %q %v; not, %q %v", again, ok2, text, ok)
		}
	})
}
