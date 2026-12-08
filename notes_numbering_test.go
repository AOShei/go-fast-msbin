package gofastmsbin_test

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// Footnotes are numbered as the document says, as go-fast-ooxml numbers
// them from numFmt, numStart and numRestart: in a file of Word 97 or
// 2000 the Dop gives the format (nfcFtnRef), the first number (nFtn) and
// when the count restarts (rncFtn); a section's own changes (sprmSNFtn,
// sprmSNfcFtnRef, sprmSRncFtn) say more for the section. Before, every
// document gave 1, 2, 3.
func TestFootnoteNumbering(tt *testing.T) {
	notes := [][]t.DocPara{{{Text: "\x02 First."}}, {{Text: "\x02 Second."}}, {{Text: "\x02 Third."}}}
	main := []t.DocPara{{Text: "One\x02 two\x02."}, {Text: "Three\x02."}}
	markers := func(d t.DocFile) string {
		doc := mustExtract(tt, wordFileOf(d), nil)
		var m []string
		for _, b := range doc.Parts[0].Blocks {
			if b.Kind == gofastcore.KindFootnote {
				m = append(m, b.Marker)
			}
		}
		return strings.Join(m, " ")
	}
	if got := markers(t.DocFile{Main: main, Footnotes: notes}); got != "1 2 3" {
		tt.Errorf("default: %s", got)
	}
	// The Dop: lower-case letters from 5.
	dop := make([]byte, 500)
	binary.LittleEndian.PutUint16(dop[2:], 5<<2)
	binary.LittleEndian.PutUint16(dop[492:], 4)
	if got := markers(t.DocFile{Main: main, Footnotes: notes, Dop: dop}); got != "e f g" {
		tt.Errorf("the Dop: %s", got)
	}
	// A second section (from the second paragraph) that restarts the
	// count in upper-case Roman numerals.
	sections := []t.DocSection{{CP: 0}, {CP: len(main[0].Text) + 1, Sepx: t.Cat(t.Sprm(0x303C, 1), t.Sprm(0x5040, 1, 0))}}
	if got := markers(t.DocFile{Main: main, Footnotes: notes, Sections: sections}); got != "1 2 I" {
		tt.Errorf("sections: %s", got)
	}
}
