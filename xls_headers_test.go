package gofastmsbin_test

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// pageLines gives a part's headers and footers, in order, with where
// they stand among its blocks and whether they are declared hidden.
func pageLines(part *gofastcore.Part) []string {
	var out []string
	for i, b := range part.Blocks {
		if b.Kind == gofastcore.KindHeader || b.Kind == gofastcore.KindFooter {
			out = append(out, fmt.Sprintf("%d %s %q hidden=%v", i, b.Kind, b.Text, b.Display == gofastcore.DisplayHidden))
		}
	}
	return out
}

// A sheet's page headers and footers are header and footer blocks, the
// headers before its cells and the footers after, as go-fast-ooxml gives
// a .xlsx sheet's: the left, centre and right sections a tab apart, the
// fields Excel fills in as its dialog names them, "&&" an "&", what sets
// how the text looks left out. The even pages' and the first page's
// (the HeaderFooter record) follow, declared hidden where the sheet
// says they do not differ; a custom view's are not the sheet's own.
func TestSheetHeadersAndFooters(tt *testing.T) {
	recs := [][]byte{
		t.HeaderRec(`&L&"Arial,Bold"&14Left &B&KFF0000red&C&P of &N&R&D &T`),
		t.FooterRec("&LTom && Jerry&C&F&R&A &Z&G"),
		t.Label(0, 0, xfGeneral, "cell"),
		t.HeaderFooter(false, true, 0, "", "&CEven footer", "&CFirst page", ""),
		// A custom view, with its own texts.
		t.Rec(0x01AA, make([]byte, 16)...), t.HeaderRec("&CView header"), t.Rec(0x01AB),
		t.HeaderFooter(true, true, 7, "View even", "", "", ""),
	}
	doc := mustExtract(tt, book(nil, t.Sheet{Name: "S", Records: recs}), nil)
	got := pageLines(&doc.Parts[0])
	want := []string{
		`0 header "Left red\t&[Page] of &[Pages]\t&[Date] &[Time]" hidden=false`,
		`1 header "First page" hidden=false`,
		`3 footer "Tom & Jerry\t&[File]\t&[Tab] &[Path]&[Picture]" hidden=false`,
		`4 footer "Even footer" hidden=true`,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(doc.Parts[0].Blocks) != 5 || doc.Parts[0].Blocks[2].Kind != gofastcore.KindTable {
		tt.Errorf("blocks: %+v", doc.Parts[0].Blocks)
	}
	// A sheet with an empty header and no footer, and nothing else, has
	// no text.
	doc = mustExtract(tt, book(nil, t.Sheet{Name: "S", Records: [][]byte{t.HeaderRec(""), t.Label(0, 0, xfGeneral, "x")}}), nil)
	if got := pageLines(&doc.Parts[0]); len(got) != 0 {
		tt.Errorf("an empty header: %q", got)
	}
}

// A workbook of Excel 5 or 95 writes a header's length in a byte, its
// characters in the workbook's code page.
func TestSheetHeaderExcel95(tt *testing.T) {
	globals := [][]byte{t.CodePage(1251), t.Font5("Arial"), t.XF5(0, 0)}
	sheet := [][]byte{
		t.Rec(0x0014, t.Cat([]byte{12}, []byte("&C\xcf\xf0\xe8\xe2\xe5\xf2&R&P"))...),
		t.Label5(0, 0, 0, "x"),
	}
	data := cfbtest.Compound(map[string][]byte{"Book": t.Workbook5(globals, t.Sheet{Name: "S", Records: sheet})})
	doc := mustExtract(tt, data, nil)
	if got := pageLines(&doc.Parts[0]); fmt.Sprint(got) != fmt.Sprint([]string{`0 header "Привет\t&[Page]" hidden=false`}) {
		tt.Errorf("got %q", got)
	}
}
