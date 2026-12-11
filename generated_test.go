package gofastmsbin_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-msbin"
)

// The workbooks of known content that testdata/gen/fixtures.py writes
// with xlwt (and their .xlsx twins, with openpyxl), with the documents
// this library must make of them. The workbooks are not committed: the
// script writes them into testdata/corpus/fixtures/, and CI runs it before
// the tests. Where they are absent the tests are skipped, unless
// GOFASTMSBIN_FIXTURES is "require", as CI sets it.

const (
	fixturesDir = "testdata/corpus/fixtures"
	genDir      = "testdata/gen"
)

type fixtureManifest struct {
	Files map[string]struct {
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

// generatedFixture returns the path of a generated file, having checked
// that it is the one the manifest lists; the test is skipped where the
// file is absent, unless the fixtures are required.
func generatedFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(genDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m fixtureManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want, ok := m.Files[name]
	if !ok {
		t.Fatalf("%s is not in %s/manifest.json", name, genDir)
	}
	path := filepath.Join(fixturesDir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.Getenv("GOFASTMSBIN_FIXTURES") == "require" {
			t.Fatalf("%s: %v (run python3 -I testdata/gen/fixtures.py)", name, err)
		}
		t.Skipf("%s is not there: run python3 -I testdata/gen/fixtures.py", name)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != want.SHA256 || int64(len(data)) != want.Size {
		t.Fatalf("%s: %d bytes, SHA-256 %s; the manifest says %d bytes, %s: run testdata/gen/fixtures.py again",
			name, len(data), got, want.Size, want.SHA256)
	}
	return path
}

// asJSON gives v as encoding/json reads it back: maps, slices, strings,
// numbers and truth values, so that two documents compare whole.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// jsonDiff lists where two values read from JSON differ, by path.
func jsonDiff(path string, want, got any, out []string) []string {
	show := func(v any) string {
		b, _ := json.Marshal(v)
		if len(b) > 200 {
			b = append(b[:200], "..."...)
		}
		return string(b)
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return append(out, fmt.Sprintf("%s: want %s, got %s", path, show(want), show(got)))
		}
		keys := map[string]bool{}
		for k := range w {
			keys[k] = true
		}
		for k := range g {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			wv, inW := w[k]
			gv, inG := g[k]
			switch {
			case !inG:
				out = append(out, fmt.Sprintf("%s.%s: missing, want %s", path, k, show(wv)))
			case !inW:
				out = append(out, fmt.Sprintf("%s.%s: not expected, got %s", path, k, show(gv)))
			default:
				out = jsonDiff(path+"."+k, wv, gv, out)
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			return append(out, fmt.Sprintf("%s: want %s, got %s", path, show(want), show(got)))
		}
		if len(w) != len(g) {
			out = append(out, fmt.Sprintf("%s: want %d entries, got %d", path, len(w), len(g)))
		}
		for i := 0; i < min(len(w), len(g)); i++ {
			out = jsonDiff(fmt.Sprintf("%s[%d]", path, i), w[i], g[i], out)
		}
	default:
		if !reflect.DeepEqual(want, got) {
			out = append(out, fmt.Sprintf("%s: want %s, got %s", path, show(want), show(got)))
		}
	}
	return out
}

// sameJSON fails the test where got is not want, listing the differences.
func sameJSON(t *testing.T, what string, want, got any) {
	t.Helper()
	diffs := jsonDiff("", want, got, nil)
	for i, d := range diffs {
		if i == 40 {
			t.Errorf("%s: %d differences more", what, len(diffs)-i)
			break
		}
		t.Errorf("%s: %s", what, d)
	}
}

var generatedBooks = []string{"classeur", "dates1904", "nombres"}

// Each generated workbook gives exactly the document written from what
// was put in it: its sheets, cells as their formats show them, tables,
// merges, hidden rows, columns and sheets, page headers and footers, and
// with Options.Cells the type and the stored value of each value.
func TestGeneratedFixtures(t *testing.T) {
	for _, book := range generatedBooks {
		t.Run(book, func(t *testing.T) {
			path := generatedFixture(t, book+".xls")
			for _, c := range []struct {
				suffix string
				opts   *gofastcore.Options
			}{
				{".json", nil},
				{".cells.json", &gofastcore.Options{Cells: true}},
			} {
				raw, err := os.ReadFile(filepath.Join(genDir, "expected", book+c.suffix))
				if err != nil {
					t.Fatal(err)
				}
				var want any
				if err := json.Unmarshal(raw, &want); err != nil {
					t.Fatal(err)
				}
				doc, err := gofastmsbin.ExtractFile(context.Background(), path, c.opts)
				if err != nil {
					t.Fatal(err)
				}
				if err := doc.Validate(); err != nil {
					t.Errorf("%s: %v", book+c.suffix, err)
				}
				sameJSON(t, book+c.suffix, want, asJSON(t, doc))
			}
		})
	}
}

// A generated workbook and its .xlsx twin, written by openpyxl from the
// same content, give the same sheets, block by block and cell by cell,
// read by this library and by go-fast-ooxml's command (built from
// ../go-fast-ooxml, or from GOFASTOOXML_SRC). Only the source and the
// metadata differ: openpyxl writes properties that xlwt does not.
func TestGeneratedTwins(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(genDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	bin := ooxmlCommand(t)
	for _, book := range generatedBooks {
		if !bytes.Contains(raw, []byte(`"`+book+`.xlsx"`)) {
			continue // no twin
		}
		t.Run(book, func(t *testing.T) {
			path := generatedFixture(t, book+".xls")
			twin := generatedFixture(t, book+".xlsx")
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			out, err := exec.CommandContext(ctx, bin, "-quiet", twin).Output()
			if err != nil {
				t.Fatalf("gofastooxml %s: %v", twin, err)
			}
			var other gofastcore.Document
			if err := json.Unmarshal(out, &other); err != nil {
				t.Fatal(err)
			}
			doc, err := gofastmsbin.ExtractFile(ctx, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Parts) == 0 {
				t.Fatal("no sheets")
			}
			sameJSON(t, book+".xls against "+book+".xlsx", asJSON(t, other.Parts), asJSON(t, doc.Parts))
			if !strings.EqualFold(other.Source.Format, "xlsx") {
				t.Errorf("the twin is read as %q", other.Source.Format)
			}
		})
	}
}
