package gofastmsbin_test

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// formFieldData is a form field's data as the Data stream keeps it: a
// NilPICFAndBinData (its size, a header of 0x44 bytes) around an FFData
// ([MS-DOC] 2.9.158, 2.9.78) of the given kind (2 a drop-down list) with
// its name and entries.
func formFieldData(kind uint16, name string, entries ...string) []byte {
	xstz := func(s string) []byte {
		u := utf16.Encode([]rune(s))
		return t.Cat(t.U16(uint16(len(u))), t.U16(u...), t.U16(0))
	}
	ff := t.Cat(t.U32(0xFFFFFFFF), t.U16(kind, 0, 0), xstz(name))
	if kind == 0 {
		ff = append(ff, xstz("")...)
	} else {
		ff = append(ff, t.U16(0)...)
	}
	for range 5 {
		ff = append(ff, xstz("")...)
	}
	if kind == 2 {
		ff = append(ff, t.U16(0xFFFF, uint16(len(entries)), 0)...)
		for _, e := range entries {
			u := utf16.Encode([]rune(e))
			ff = append(ff, t.Cat(t.U16(uint16(len(u))), t.U16(u...))...)
		}
	}
	head := make([]byte, 0x44)
	binary.LittleEndian.PutUint32(head, uint32(0x44+len(ff)))
	binary.LittleEndian.PutUint16(head[4:], 0x44)
	return append(head, ff...)
}

// A drop-down form field of a Word document gives its entries as a
// choices note after its paragraph, with the field's name, as
// go-fast-rtf and go-fast-odf give theirs; what was chosen is text, as
// before. One whose data cannot be read is counted, as before.
func TestWordFormFieldChoices(tt *testing.T) {
	colours, sizes := formFieldData(2, "Colour", "Red", "Green", "Blue"), formFieldData(2, "Size", "Small", "Large")
	data := func(n int) []byte {
		return t.Cat(t.Sprm(0x0855, 1), t.Sprm(0x0806, 1), t.Sprm(0x6A03, byte(n), byte(n>>8), byte(n>>16), byte(n>>24)))
	}
	text := "Colour: \x13 FORMDROPDOWN \x01\x14Red\x15, size: \x13 FORMDROPDOWN \x01\x14Large\x15."
	first := strings.IndexByte(text, 0x01)
	second := first + 1 + strings.IndexByte(text[first+1:], 0x01)
	runs := []t.DocRun{{Len: first}, {Len: 1, Chpx: data(0)}, {Len: second - first - 1}, {Len: 1, Chpx: data(len(colours))}, {Len: len(text) - second - 1}}
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{{Text: text, Runs: runs}, {Text: "Or \x13 FORMDROPDOWN \x14Blue\x15."}}})
	streams["Data"] = t.Cat(colours, sizes)
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		line := b.Kind.String() + " " + b.Text
		if b.Kind == gofastcore.KindNote {
			line = b.Attrs[gofastcore.AttrNoteType] + " " + b.Attrs[gofastcore.AttrField] + " " + b.Text
		}
		got = append(got, line)
	}
	wantLines(tt, "blocks", got, []string{
		"paragraph Colour: Red, size: Large.", "field  FORMDROPDOWN", "field  FORMDROPDOWN",
		"choices Colour Red\nGreen\nBlue", "choices Size Small\nLarge",
		"paragraph Or Blue.", "field  FORMDROPDOWN",
	})
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "1 drop-down list of a form field (its entries)" {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
}
