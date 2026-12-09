package gofastmsbin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-msbin"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// openedLike checks that a file opened another way gives the part
// OpenBytes gives of the same bytes, and the source's size and format.
func openedLike(tt *testing.T, f *gofastmsbin.File, data []byte) {
	tt.Helper()
	ref, err := gofastmsbin.OpenBytes(data, nil)
	if err != nil {
		tt.Fatal(err)
	}
	defer ref.Close()
	got, err := f.Part(context.Background(), 1)
	if err != nil {
		tt.Fatal(err)
	}
	want, err := ref.Part(context.Background(), 1)
	if err != nil {
		tt.Fatal(err)
	}
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) || len(got.Blocks) == 0 || got.Blocks[0].Text != "Opened." {
		tt.Errorf("part:\n%s\nwant\n%s", g, w)
	}
	if s := f.Source(); s.Format != "doc" || s.Size != int64(len(data)) {
		tt.Errorf("source: %+v", s)
	}
}

// Open reads a file by its name, which it records as the source's name.
func TestOpen(tt *testing.T) {
	data := wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "Opened."}}})
	path := filepath.Join(tt.TempDir(), "letter.doc")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		tt.Fatal(err)
	}
	f, err := gofastmsbin.Open(path, nil)
	if err != nil {
		tt.Fatal(err)
	}
	openedLike(tt, f, data)
	if name := f.Source().Name; name != "letter.doc" {
		tt.Errorf("source name %q", name)
	}
	if err := f.Close(); err != nil {
		tt.Error(err)
	}
	if _, err := gofastmsbin.Open(filepath.Join(tt.TempDir(), "missing.doc"), nil); err == nil {
		tt.Error("a missing file opened")
	}
}

// OpenReaderAt reads a file through an io.ReaderAt of the size given.
func TestOpenReaderAt(tt *testing.T) {
	data := wordFileOf(t.DocFile{Main: []t.DocPara{{Text: "Opened."}}})
	f, err := gofastmsbin.OpenReaderAt(bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Name: "read.doc"})
	if err != nil {
		tt.Fatal(err)
	}
	defer f.Close()
	openedLike(tt, f, data)
	if name := f.Source().Name; name != "read.doc" {
		tt.Errorf("source name %q", name)
	}
}
