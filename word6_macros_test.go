package gofastmsbin_test

import (
	"encoding/binary"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// word6Macros reads a Word 6/95 document and returns its warnings of
// active content, unread content and damage, and its stored blocks.
func word6Macros(tt *testing.T, d t.Word6Doc) (active, unread, damaged string, stored []gofastcore.Block) {
	tt.Helper()
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": d.Stream()}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); ok {
		if w.Severity != gofastcore.SeverityInfo {
			tt.Errorf("%+v", w)
		}
		active = w.Message
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		if w.Severity != gofastcore.SeverityWarning {
			tt.Errorf("%+v", w)
		}
		unread = w.Message
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputStreamDamaged); ok {
		damaged = w.Message
	}
	for _, p := range doc.Parts {
		if p.Kind == gofastcore.PartStored {
			stored = p.Blocks
		}
	}
	return active, unread, damaged, stored
}

// The WordBasic macros of a Word 6/95 template are active content, and
// their code, which is tokenized, is counted as not read; an
// execute-only macro's, whose code is XORed, is counted as such. Each
// macro's name and description are given in the stored part. The menus
// and toolbars before the names are stepped over.
func TestWord6Macros(tt *testing.T) {
	code := []byte{1, 0, 0x64, 0x1B, 0x69, 4}
	for _, extras := range []bool{false, true} {
		d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", MacroExtras: extras, Macros: []t.Word6Macro{
			{Name: "AutoOpen", Desc: "Runs when the document opens.", Code: code},
			{Name: "Tidy", Code: code},
			{Name: "Locked", Desc: "Execute-only.", Key: 0x5A, Code: code},
		}}
		active, unread, damaged, stored := word6Macros(tt, d)
		if active != "3 WordBasic macros; none of it is run" {
			tt.Errorf("extras %v: %q", extras, active)
		}
		if unread != "2 WordBasic macros (their code not read), 1 execute-only WordBasic macro (its code not read)" {
			tt.Errorf("extras %v: %q", extras, unread)
		}
		if damaged != "" {
			tt.Errorf("extras %v: %q", extras, damaged)
		}
		want := [][2]string{{"AutoOpen", "AutoOpen: Runs when the document opens."}, {"Tidy", "Tidy"}, {"Locked", "Locked: Execute-only."}}
		if len(stored) != len(want) {
			tt.Fatalf("extras %v: %+v", extras, stored)
		}
		for i, b := range stored {
			if b.Kind != gofastcore.KindParagraph || b.Text != want[i][1] || b.Attrs[gofastcore.AttrName] != want[i][0] ||
				b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro {
				tt.Errorf("extras %v: block %d: %+v", extras, i, b)
			}
		}
	}
}

// A command table with no macros (0xFF 0x40, as Word writes it for a
// document with none) and a document with none say nothing.
func TestWord6NoMacros(tt *testing.T) {
	for _, cmds := range [][]byte{{0xFF, 0x40}, nil} {
		d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", Cmds: cmds}
		active, unread, damaged, stored := word6Macros(tt, d)
		if active != "" || unread != "" || damaged != "" || stored != nil {
			tt.Errorf("%x: %q %q %q %+v", cmds, active, unread, damaged, stored)
		}
	}
}

// A macro the table names nowhere is still counted, and gives nothing in
// the stored part; with no named macro, there is no stored part.
func TestWord6MacrosUnnamed(tt *testing.T) {
	code := []byte{1, 0, 0x64}
	d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", Macros: []t.Word6Macro{{Code: code}, {Name: "Named", Code: code}}}
	active, unread, damaged, stored := word6Macros(tt, d)
	if active != "2 WordBasic macros; none of it is run" || unread != "2 WordBasic macros (their code not read)" || damaged != "" {
		tt.Errorf("%q %q %q", active, unread, damaged)
	}
	if len(stored) != 1 || stored[0].Text != "Named" {
		tt.Errorf("%+v", stored)
	}
	d.Macros = d.Macros[:1]
	active, unread, _, stored = word6Macros(tt, d)
	if active != "1 WordBasic macro; none of it is run" || unread != "1 WordBasic macro (its code not read)" || stored != nil {
		tt.Errorf("%q %q %+v", active, unread, stored)
	}
}

// A command table that cannot be read to its end is damaged: one that
// lies past the stream, one that does not begin with 0xFF, one cut short
// before its end, one with a record of a kind not known, one whose
// string table runs past its length, and one that declares a macro whose
// code lies outside the stream. The macros read before the damage, whose
// code is in the stream, are counted and named; nothing is lost.
func TestWord6MacrosDamaged(tt *testing.T) {
	code := []byte{1, 0, 0x64}
	d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", Macros: []t.Word6Macro{{Name: "AutoNew", Code: code}, {Name: "Other", Code: code}}}
	good := d.Stream()
	le := binary.LittleEndian
	fc, lcb := int(le.Uint32(good[0x118:])), int(le.Uint32(good[0x11C:]))
	table := good[fc : fc+lcb]
	const msg = "1 stream could not be read to its end (the macro table)"
	cases := []struct {
		name   string
		active string
		stored int
		change func(s []byte)
	}{
		{name: "past the stream", change: func(s []byte) { le.PutUint32(s[0x11C:], uint32(len(s))) }},
		{name: "length 1", change: func(s []byte) { le.PutUint32(s[0x11C:], 1) }},
		{name: "no 0xFF", change: func(s []byte) { s[fc] = 0xFE }},
		{name: "cut short", active: "2 WordBasic macros; none of it is run", stored: 2,
			change: func(s []byte) { le.PutUint32(s[0x11C:], uint32(lcb-1)) }},
		{name: "unknown record", active: "2 WordBasic macros; none of it is run",
			change: func(s []byte) { s[fc+2+2+48] = 0x07 }},
		{name: "strings past their length", active: "2 WordBasic macros; none of it is run",
			change: func(s []byte) { s[fc+2+2+48+3] = 0x7F }},
		{name: "code outside", active: "1 WordBasic macro; none of it is run", stored: 1,
			change: func(s []byte) { le.PutUint32(s[fc+4+24+20:], uint32(len(s))) }},
	}
	if table[2+2+48] != 0x10 || table[2+2+48+3] != 7 {
		tt.Fatalf("the table is not as the cases expect: %x", table)
	}
	for _, c := range cases {
		s := append([]byte(nil), good...)
		c.change(s)
		doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": s}), nil)
		w, ok := warning(doc.Warnings, gofastcore.WarnInputStreamDamaged)
		if !ok || w.Message != msg {
			tt.Errorf("%s: %+v", c.name, doc.Warnings)
		}
		a, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent)
		if a.Message != c.active {
			tt.Errorf("%s: %q", c.name, a.Message)
		}
		n := 0
		for _, p := range doc.Parts {
			if p.Kind == gofastcore.PartStored {
				n = len(p.Blocks)
			}
		}
		if n != c.stored {
			tt.Errorf("%s: %d stored blocks", c.name, n)
		}
		if len(doc.Parts) == 0 || len(doc.Parts[0].Blocks) != 1 || doc.Parts[0].Blocks[0].Text != "Body." {
			tt.Errorf("%s: %+v", c.name, doc.Parts)
		}
	}
}
