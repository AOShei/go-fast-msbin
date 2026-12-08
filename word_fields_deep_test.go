package gofastmsbin_test

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// Fields nested past the bound on their depth cost what the bound
// allows: what is kept of each is a bit, not a field, and the text in
// them is not checked against every field around it. Their results are
// text, their codes are not kept, and that is said; the fields within
// the bound are read as ever. A field past the bound that brings in
// another file or runs something is still counted, by its type.
func TestWordFieldsNestedDeep(tt *testing.T) {
	const deep, text = 200000, 20000
	body := strings.Repeat("a", text)
	main := "S " + strings.Repeat("\x13 QUOTE \x14", deep) + body + strings.Repeat("\x15", deep) + " end."
	data := wordFileOf(t.DocFile{Main: []t.DocPara{{Text: main}}})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	doc := mustExtract(tt, data, nil)
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	p := doc.Parts[0]
	codes := 0
	for _, b := range p.Blocks[1:] {
		if b.Kind == gofastcore.KindNote && b.Text == "QUOTE" {
			codes++
		}
	}
	if len(p.Blocks) != 65 || p.Blocks[0].Text != "S "+body+" end." || codes != 64 {
		tt.Errorf("%d blocks, %d codes", len(p.Blocks), codes)
	}
	if _, ok := partWarning(p, gofastcore.WarnLimitExceeded, "fields nested more than 64 deep"); !ok {
		tt.Errorf("%+v", p.Warnings)
	}
	tt.Logf("%d fields nested, %d characters in them: %v, %d MB allocated", deep, text, took, allocated>>20)
	// Kept as fields, each character checked against every field around
	// it, the nested fields took 80 s and allocated 198 MB; kept as bits,
	// 0.04 s and 110 MB.
	limit := 2 * time.Second
	if underRace {
		limit = time.Minute
	}
	if took > limit || allocated > 150<<20 {
		tt.Errorf("%d fields nested took %v and allocated %d MB", deep, took, allocated>>20)
	}

	// A field past the bound that brings in another file, or runs a
	// program, is counted.
	main = strings.Repeat("\x13 QUOTE \x14", 64) + "\x13 INCLUDETEXT \"a.doc\" \x14in\x15 \x13 DDEAUTO x y \x14z\x15" + strings.Repeat("\x15", 64) + "."
	doc = mustExtract(tt, wordFileOf(t.DocFile{Main: []t.DocPara{{Text: main}}}), nil)
	if p := doc.Parts[0]; len(p.Blocks) == 0 || p.Blocks[0].Text != "in z." {
		tt.Errorf("%+v", p.Blocks)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok {
		tt.Errorf("%+v", doc.Warnings)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok {
		tt.Errorf("%+v", doc.Warnings)
	}
}
