package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// partWarning returns the first warning of the part with the code whose
// message holds sub.
func partWarning(p gofastcore.Part, code, sub string) (gofastcore.Warning, bool) {
	for _, w := range p.Warnings {
		if w.Code == code && strings.Contains(w.Message, sub) {
			return w, true
		}
	}
	return gofastcore.Warning{}, false
}

// A footnote of a document of Word 6 or 95 records its location, its story's
// characters in the document's one count (after the main text), as a
// Word 97 footnote has; a field in it that brings in another file is
// counted, as one in the body is.
func TestWord6NotePlaces(tt *testing.T) {
	text := "Body\x02 text.\r"
	notes := []string{"\x02 A note.", "\x02 See \x13 INCLUDETEXT \"other.doc\" \x14other\x15."}
	text += "More\x02 text.\r"
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text, Footnotes: notes}.Stream()}), nil)
	var got []gofastcore.Block
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindFootnote {
			got = append(got, b)
		}
	}
	if len(got) != 2 {
		tt.Fatalf("%+v", doc.Parts[0].Blocks)
	}
	at := int64(len(text))
	for i, b := range got {
		want := gofastcore.Location{Chars: uint32(at), CharsLength: uint32(len(notes[i]) + 1)}
		if b.Loc != want {
			tt.Errorf("footnote %d %q: %+v, want %+v", i, b.Text, b.Loc, want)
		}
		at += int64(len(notes[i]) + 1)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok {
		tt.Errorf("the field in the footnote is not counted: %+v", doc.Warnings)
	}
}

// Comments of a document of Word 6 or 95 past the bound on their number
// are not read, and that is said, as of a Word 97 document.
func TestWord6CommentsBound(tt *testing.T) {
	const n = 1<<20 + 3
	text := "Body.\r"
	comments := make([]t.Word6Comment, n)
	for i := range comments {
		// Referred to past the main text: no paragraph gives them, and
		// only the bound is looked at.
		comments[i] = t.Word6Comment{At: len(text) + 1, Text: "c"}
	}
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text,
		Comments: comments, Authors: []string{"Ann"}}.Stream()}), nil)
	if w, ok := partWarning(doc.Parts[0], gofastcore.WarnLimitExceeded, "comments"); !ok || !strings.Contains(w.Message, "3 notes") {
		tt.Errorf("%+v", doc.Parts[0].Warnings)
	}
}

// Fields of a document of Word 6 or 95 nested deeper than the bound are
// read as Word 97's are: their results are text, their codes are not
// kept, and that is said. A field's code past its bound is cut there,
// and that is said.
func TestWord6FieldBounds(tt *testing.T) {
	text := "S " + strings.Repeat("\x13 QUOTE \x14", 65) + "deep" + strings.Repeat("\x15", 65) + ".\rNext.\r"
	doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text}.Stream()}), nil)
	p := doc.Parts[0]
	var paras []string
	codes := 0
	for _, b := range p.Blocks {
		switch {
		case b.Kind == gofastcore.KindParagraph:
			paras = append(paras, b.Text)
		case b.Kind == gofastcore.KindNote && b.Text == "QUOTE":
			codes++
		default:
			tt.Errorf("%+v", b)
		}
	}
	if strings.Join(paras, "|") != "S deep.|Next." || codes != 64 {
		tt.Errorf("%q, %d codes", paras, codes)
	}
	if _, ok := partWarning(p, gofastcore.WarnLimitExceeded, "fields nested more than 64 deep"); !ok {
		tt.Errorf("%+v", p.Warnings)
	}

	// The same, with no results: the deepest field's code is not kept,
	// and is not text.
	text = "S " + strings.Repeat("\x13 SET x ", 65) + "deep" + strings.Repeat("\x15", 65) + ".\r"
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text}.Stream()}), nil)
	paras, codes = nil, 0
	for _, b := range doc.Parts[0].Blocks {
		switch {
		case b.Kind == gofastcore.KindParagraph:
			paras = append(paras, b.Text)
		case b.Kind == gofastcore.KindNote && b.Text == "SET x":
			codes++
		default:
			tt.Errorf("%+v", b)
		}
	}
	if strings.Join(paras, "|") != "S ." || codes != 64 {
		tt.Errorf("%q, %d codes", paras, codes)
	}

	// A DDE field is active content, as in a Word 97 document.
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: "a \x13 DDEAUTO x y \x14z\x15.\r"}.Stream()}), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || !strings.Contains(w.Message, "1 DDE field") {
		tt.Errorf("%+v", doc.Warnings)
	}

	// A field past the bound that brings in another file, or runs a
	// program, is counted, by the first word of its code.
	text = strings.Repeat("\x13 QUOTE \x14", 64) + "\x13 INCLUDETEXT \"a.doc\" \x14in\x15 \x13 DDEAUTO x y \x14z\x15" + strings.Repeat("\x15", 64) + ".\r"
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text}.Stream()}), nil)
	if p := doc.Parts[0]; len(p.Blocks) == 0 || p.Blocks[0].Text != "in z." {
		tt.Errorf("%+v", p.Blocks)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok {
		tt.Errorf("%+v", doc.Warnings)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok {
		tt.Errorf("%+v", doc.Warnings)
	}

	long := "QUOTE " + strings.Repeat("a", 70000)
	text = "Before \x13 " + long + " \x14shown\x15 after.\r"
	doc = mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0409, Text: text}.Stream()}), nil)
	p = doc.Parts[0]
	if len(p.Blocks) != 2 || p.Blocks[0].Text != "Before shown after." || p.Blocks[1].Kind != gofastcore.KindNote ||
		!strings.HasPrefix(long, p.Blocks[1].Text) || len(p.Blocks[1].Text) != 1<<16-1 {
		tt.Errorf("%d blocks", len(p.Blocks))
	}
	if _, ok := partWarning(p, gofastcore.WarnLimitExceeded, "field codes longer than"); !ok {
		tt.Errorf("%+v", p.Warnings)
	}
}

// The warning about characters a code page does not define names the
// code page they were in: in a document whose runs are in the code
// pages of their fonts, that of the run's font.
func TestWord6UnmappedCodePage(tt *testing.T) {
	// 0xD2 is a character the Greek code page (1253) does not define;
	// the document's own is Japanese (932), by its language.
	text := "\xe1\xe2\xd2 \x93\xfa\x96\x7b\r"
	font := func(n byte) []byte { return []byte{93, n, 0} } // sprmCFtc
	for _, o := range []*gofastcore.Options{nil, {Spans: true}} {
		doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": t.Word6Doc{Lid: 0x0411, Text: text,
			Fonts: []string{"Arial Greek", "MS Mincho"}, FontCharsets: []byte{161, 128},
			Runs: []t.Word6Run{{Len: 4, Chpx: font(0)}, {Len: 5, Chpx: font(1)}}}.Stream()}), o)
		p := doc.Parts[0]
		if len(p.Blocks) != 1 || p.Blocks[0].Text != "\u03b1\u03b2\ufffd \u65e5\u672c" {
			tt.Errorf("%+v", p.Blocks)
		}
		if w, ok := partWarning(p, gofastcore.WarnTextUnmappedGlyphs, ""); !ok || w.Message != "1 characters in code page 1253, which it does not define or which is not known here, are U+FFFD" {
			tt.Errorf("%+v", p.Warnings)
		}
	}
}
