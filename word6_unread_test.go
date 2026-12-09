package gofastmsbin_test

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A paragraph of a document of Word 6 or 95 that the file says is
// numbered and that is given without its number is counted in
// input.unread_content: an outline level's, a heading style's, and a
// numbered list's where Word was not seen to count it (an empty
// paragraph, one after it, one in a table, one in a note, one numbered
// with the higher levels). A paragraph given its number is not counted,
// nor one of bullets, one whose descriptor gives no number, one that
// says it is in no list though its style is, or the mark that ends a
// table's row; a paragraph with a page break inside it is counted once.
func TestWord6UnnumberedParagraphs(tt *testing.T) {
	anld := func(nfc byte, before, after string, flags byte) []byte {
		a := make([]byte, 52)
		a[0], a[1], a[2], a[3] = nfc, byte(len(before)), byte(len(after)), flags
		a[6], a[7] = 0xFF, 0xFF // the paragraph's font
		a[10] = 1
		copy(a[20:], before+after)
		return a
	}
	list := func(kind byte, a []byte) []byte {
		return t.Cat([]byte{13, kind, 12, byte(len(a))}, a)
	}
	dot := anld(0, "", ".", 0)
	type para struct {
		text    string
		papx    []byte
		istd    byte
		counted bool
	}
	styles := []t.Word6Style{
		{Sti: 1, Base: 0x0FFF, Papx: list(1, dot)},
		{Sti: 2, Base: 0x0FFF, Papx: list(2, anld(255, "", "", 0))},
		{Sti: 0x0FFE, Base: 1},
	}
	// Each document's paragraphs (the last a footnote's, where it has
	// one), and the blocks that have a number or are headings.
	docs := []struct {
		paras  []para
		note   bool
		want   string
		blocks []string
	}{{
		[]para{
			{"Intro.\r", nil, 0, false},
			{"one\r", list(10, dot), 0, false}, // 1.
			{"\r", list(10, dot), 0, true},     // empty
			{"lost\r", list(10, dot), 0, true}, // after an empty one
			{"Plain.\r", nil, 0, false},
			{"Outline\r", list(2, dot), 0, true},
			{"dot\r", list(11, anld(255, "o", "", 0)), 0, false},
			{"with the levels\r", list(10, anld(0, "", ".", 0x04)), 0, true}, // fPrev
			{"Plain.\r", nil, 0, false},
			{"levels one\x0clevels two\r", list(10, anld(0, "", ".", 0x04)), 0, true}, // once
		},
		false,
		"5 numbered paragraphs (their numbers)",
		[]string{"list_item [1.] one", "list_item [o] dot"},
	}, {
		[]para{
			{"Heading\r", nil, 1, true},              // its style's numbers
			{"Unnumbered heading\r", nil, 2, false},  // its style's descriptor gives no number
			{"Opted out\r", []byte{13, 0}, 1, false}, // in no list, though its style is
			{"By its base\r", nil, 3, true},          // the numbers of the style its style is based on
			{"cell\x07", list(10, dot), 0, true},
			{"\x07", t.Cat(list(10, dot), []byte{25, 1}), 0, false}, // the end of the row
			{"Note\x02.\r", nil, 0, false},
			{"numbered note\r", list(10, dot), 0, true}, // the footnote
		},
		true,
		"4 numbered paragraphs (their numbers)",
		[]string{"heading [] Heading", "heading [] Unnumbered heading", "heading [] Opted out", "footnote [1] numbered note"},
	}}
	for i, c := range docs {
		var text string
		var ps []t.Word6Para
		var notes []string
		counted := 0
		for k, p := range c.paras {
			if c.note && k == len(c.paras)-1 {
				notes = append(notes, p.text[:len(p.text)-1])
			} else {
				text += p.text
			}
			ps = append(ps, t.Word6Para{Len: len(p.text), Papx: p.papx, Istd: p.istd})
			if p.counted {
				counted++
			}
		}
		for _, wide := range []bool{false, true} {
			d := t.Word6Doc{Lid: 0x0409, Text: text, Footnotes: notes, Fonts: []string{"Times New Roman"},
				Paras: ps, Styles: styles, Wide: wide}
			doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), nil)
			w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
			if !ok || w.Severity != gofastcore.SeverityWarning || w.Message != c.want || c.want != strconv.Itoa(counted)+" numbered paragraphs (their numbers)" {
				tt.Errorf("document %d (wide %v): %+v", i+1, wide, doc.Warnings)
			}
			// What is read is as before: the numbers given, the headings
			// without numbers.
			got := []string{}
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind == gofastcore.KindHeading || b.Marker != "" {
					got = append(got, b.Kind.String()+" ["+b.Marker+"] "+b.Text)
				}
			}
			if !reflect.DeepEqual(got, c.blocks) {
				tt.Errorf("document %d (wide %v): got\n%q\nwant\n%q", i+1, wide, got, c.blocks)
			}
		}
	}
	// Where every numbered paragraph has its number, nothing is counted.
	d := t.Word6Doc{Lid: 0x0409, Text: "one\rtwo\rPlain.\r", Fonts: []string{"Times New Roman"},
		Paras: []t.Word6Para{{Len: 4, Papx: list(10, dot)}, {Len: 4, Papx: list(10, dot)}}}
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Errorf("%+v", w)
	}
}

// A Word 6/95 template's AutoText, its glossary document, is not read:
// it is counted in input.unread_content, as one. A document that is no
// template, and a glossary document with no text, are not counted.
func TestWord6AutoText(tt *testing.T) {
	d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", Glossary: "Kind regards\r"}
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), nil)
	w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
	if !ok || w.Severity != gofastcore.SeverityWarning || w.Message != "1 AutoText glossary (Word 6/95)" {
		tt.Errorf("%+v", doc.Warnings)
	}
	if len(doc.Parts) != 1 || len(doc.Parts[0].Blocks) != 1 || doc.Parts[0].Blocks[0].Text != "Body." {
		tt.Errorf("%+v", doc.Parts)
	}
	// Not a template: the flag fDot cleared.
	s := d.Stream()
	s[10] &^= 0x01
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": s}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Errorf("%+v", w)
	}
	// A glossary document whose block does not say it holds AutoText.
	s = d.Stream()
	at := (int(s[8]) | int(s[9])<<8) * 512
	s[at+10] &^= 0x02
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": s}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Errorf("%+v", w)
	}
	// One with no text.
	s = d.Stream()
	copy(s[at+0x34:], []byte{0, 0, 0, 0})
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": s}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Errorf("%+v", w)
	}
}
