package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/vba/vbatest"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-msbin"
	"github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// whole is the JSON of the document read whole.
func whole(t testing.TB, e *gofastmsbin.Extractor, path string, o *gofastcore.Options, indent bool) ([]byte, error) {
	doc, err := e.ExtractFile(context.Background(), path, o)
	if err != nil {
		return nil, err
	}
	// go-fast-core's AppendJSON, which writes the keys in the order of
	// the schema, as the command does; from go-fast-core v0.6.6 on,
	// encoding/json writes those of a part, a block and a span in the
	// order of their fields, which is another.
	var opts *gofastcore.JSONOptions
	if indent {
		opts = &gofastcore.JSONOptions{Indent: "  "}
	}
	out, err := doc.AppendJSON(nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n'), nil
}

// wholeRendered is the Markdown or text of the document read whole, as
// the command wrote it before it wrote a part at a time.
func wholeRendered(e *gofastmsbin.Extractor, path string, o *gofastcore.Options, md bool, render *gofastcore.RenderOptions) ([]byte, error) {
	doc, err := e.ExtractFile(context.Background(), path, o)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if md {
		err = doc.WriteMarkdown(&buf, render)
	} else {
		err = doc.WriteText(&buf, render)
	}
	return buf.Bytes(), err
}

// streamed is what the command writes a part at a time: JSON, or with
// render set Markdown (md) or text.
func streamed(e *gofastmsbin.Extractor, path string, o *gofastcore.Options, indent, md bool, render *gofastcore.RenderOptions) ([]byte, error) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	open := func(head *gofastcore.Document) gofastcore.PartWriter {
		switch {
		case render != nil && md:
			return gofastcore.NewMarkdownRenderer(w, head, render)
		case render != nil:
			return gofastcore.NewTextRenderer(w, head, render)
		case indent:
			return gofastcore.NewJSONWriter(w, head, &gofastcore.JSONOptions{Indent: "  "})
		}
		return gofastcore.NewJSONWriter(w, head, nil)
	}
	_, _, err := streamFile(context.Background(), e, path, o, w, open, func() {})
	w.Flush()
	return buf.Bytes(), err
}

// sameJSON checks one file under one set of options: the same bytes, or
// the same error and nothing written.
func sameJSON(t *testing.T, path string, o gofastcore.Options, indent bool) bool {
	t.Helper()
	e := &gofastmsbin.Extractor{}
	o.Child = func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, co *gofastcore.Options) (*gofastcore.Document, error) {
		return e.Extract(ctx, r, size, co)
	}
	o.Name = filepath.Base(path)
	a, errA := whole(t, e, path, &o, indent)
	b, errB := streamed(e, path, &o, indent, false, nil)
	return same(t, path, o, fmt.Sprintf("JSON, indent %v", indent), a, b, errA, errB)
}

// sameRendered checks one file under one set of options as sameJSON
// does, in Markdown and in text.
func sameRendered(t *testing.T, path string, o gofastcore.Options, render *gofastcore.RenderOptions) bool {
	t.Helper()
	e := &gofastmsbin.Extractor{}
	o.Child = func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, co *gofastcore.Options) (*gofastcore.Document, error) {
		return e.Extract(ctx, r, size, co)
	}
	o.Name = filepath.Base(path)
	for _, md := range []bool{true, false} {
		a, errA := wholeRendered(e, path, &o, md, render)
		b, errB := streamed(e, path, &o, false, md, render)
		what := "text"
		if md {
			what = "Markdown"
		}
		if !same(t, path, o, fmt.Sprintf("%s, %+v", what, *render), a, b, errA, errB) {
			return false
		}
	}
	return true
}

// same reports whether a file gives the same bytes read whole (a) and a
// part at a time (b), or the same error and nothing written.
func same(t *testing.T, path string, o gofastcore.Options, what string, a, b []byte, errA, errB error) bool {
	t.Helper()
	switch {
	case (errA == nil) != (errB == nil):
		t.Errorf("%s %+v: read whole: %v; a part at a time: %v", path, o.Limits, errA, errB)
		return false
	case errA != nil:
		if errA.Error() != errB.Error() || len(b) > 0 {
			t.Errorf("%s: errors %q and %q, %d bytes written", path, errA, errB, len(b))
			return false
		}
		return true
	case !bytes.Equal(a, b):
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		from := max(i-80, 0)
		t.Errorf("%s (%s, workers %d, limits %+v): differ at byte %d of %d and %d:\nwhole:    %q\nstreamed: %q",
			path, what, o.Workers, o.Limits, i, len(a), len(b), a[from:min(i+80, len(a))], b[from:min(i+80, len(b))])
		return false
	}
	return true
}

// sample writes a Word file with properties, macros and embedded files,
// and returns its path.
func sample(t *testing.T, dir, name string) string {
	t.Helper()
	fib := make([]byte, 68)
	copy(fib, []byte{0xEC, 0xA5, 0xC1, 0x00})
	fib[11] = 0x02
	streams := vbatest.VBAStreams("Macros/", 1252, vbatest.VBAModule{Name: "Module1", Code: "Sub A()\r\n  MsgBox \"<b>\"\r\nEnd Sub\r\n"})
	streams["WordDocument"], streams["1Table"] = fib, []byte{}
	streams["\x05SummaryInformation"] = msbintest.PropertyStream(msbintest.Section{Format: msbintest.FmtSummary, CodePage: 1252,
		Props: []msbintest.Prop{{ID: 2, Value: "A title & more"}}})
	streams["ObjectPool/_1/WordDocument"], streams["ObjectPool/_1/1Table"] = fib, []byte{}
	streams["ObjectPool/_2/Package"] = []byte("PK\x03\x04")
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, cfbtest.Compound(streams), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The JSON written a part at a time is, byte for byte, that of the
// document read whole, under every setting that changes what is read.
func TestStreamedJSONIsTheDocument(t *testing.T) {
	path := sample(t, t.TempDir(), "a.doc")
	for _, o := range []gofastcore.Options{
		{},
		{Workers: 1},
		{Parts: gofastcore.PartRange{First: 1, Last: 1}},
		{Parts: gofastcore.PartRange{First: 5, Last: 6}},
		{Limits: gofastcore.Limits{MaxTextBytes: 20}},
		{Limits: gofastcore.Limits{MaxDecodedBytes: 10}},
		{Limits: gofastcore.Limits{MaxDepth: 1}},
		{Limits: gofastcore.Limits{MaxParts: 1}},
	} {
		for _, indent := range []bool{false, true} {
			sameJSON(t, path, o, indent)
		}
	}
}

// renderCases are the render options the Markdown and text written a part
// at a time are checked with: the defaults, every option, and some kinds
// and reasons only.
var renderCases = []*gofastcore.RenderOptions{
	{},
	{Furniture: true, Stored: true, PartMarkers: true, LocMarkers: true, Children: true},
	{Children: true, ExcludeDisplay: gofastcore.DisplayAny, StoredKinds: []string{gofastcore.StoredMacro}},
}

// The Markdown and text written a part at a time are, byte for byte,
// those of the document read whole, under every setting that changes
// what is read.
func TestStreamedMarkdownIsTheDocument(t *testing.T) {
	path := sample(t, t.TempDir(), "a.doc")
	for _, o := range []gofastcore.Options{
		{},
		{Workers: 1},
		{Parts: gofastcore.PartRange{First: 1, Last: 1}},
		{Parts: gofastcore.PartRange{First: 5, Last: 6}},
		{Limits: gofastcore.Limits{MaxTextBytes: 20}},
		{Limits: gofastcore.Limits{MaxDecodedBytes: 10}},
		{Limits: gofastcore.Limits{MaxDepth: 1}},
		{Limits: gofastcore.Limits{MaxParts: 1}},
	} {
		for _, render := range renderCases {
			sameRendered(t, path, o, render)
		}
	}
}

// Over the corpus, the JSON written a part at a time is that of the
// document read whole, and so are the Markdown and text.
func TestStreamedJSONOverTheCorpus(t *testing.T) {
	entries, err := msbintest.Corpus(filepath.Join("..", "..", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Skip("the corpus is not downloaded")
	}
	if testing.Short() {
		entries = entries[:min(len(entries), 100)]
	}
	for i, e := range entries {
		// Indented or not, with the cells' details or without, with all
		// the workers or one: each file one way, all the ways over the
		// corpus.
		o := gofastcore.Options{Cells: i%3 == 1}
		if i%5 == 2 {
			o.Workers = 1
		}
		sameJSON(t, e.Path, o, i%2 == 1)
		sameRendered(t, e.Path, o, renderCases[i%len(renderCases)])
	}
}

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	a, b := sample(t, dir, "a.doc"), sample(t, dir, "b.dot")
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not an Office file"), 0o600)
	os.WriteFile(filepath.Join(dir, "~$a.doc"), []byte("a lock file"), 0o600)
	call := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		status := run(context.Background(), args, &out, &errs)
		return status, out.String(), errs.String()
	}
	// One file: indented JSON, a valid document.
	status, out, errs := call("-quiet", a)
	var doc gofastcore.Document
	if status != 0 || errs != "" || json.Unmarshal([]byte(out), &doc) != nil || doc.Validate() != nil || !strings.Contains(out, "\n  ") {
		t.Fatalf("status %d, %q, %.200s", status, errs, out)
	}
	if doc.Metadata.Title != "A title & more" || len(doc.Children) != 2 || doc.Children[0].Source.Format != "doc" || len(doc.Parts) != 2 {
		t.Errorf("%+v", doc.Metadata)
	}
	if !strings.Contains(out, `"A title & more"`) || !strings.Contains(out, `<b>`) {
		t.Error("HTML characters are escaped in the JSON")
	}
	// A directory: the Office files in it, each on a line.
	status, out, errs = call("-quiet", dir)
	if lines := strings.Count(out, "\n"); status != 0 || lines != 2 || errs != "" {
		t.Errorf("directory: status %d, %d lines, %q", status, lines, errs)
	}
	// Markdown and text.
	for _, format := range []string{"markdown", "text"} {
		status, out, _ = call("-format", format, "-stored", a, b)
		if status != 0 || !strings.Contains(out, "Sub A()") || !strings.Contains(out, "a.doc") {
			t.Errorf("%s: status %d, %q", format, status, out)
		}
	}
	// A file that is not one of the formats fails, and the others are read.
	status, out, errs = call(a, filepath.Join(dir, "notes.txt"))
	if status != 1 || strings.Count(out, "\n") != 1 || !strings.Contains(errs, "not a compound file") {
		t.Errorf("status %d, %q", status, errs)
	}
	for _, bad := range [][]string{{}, {"-format", "xml", a}, {"-parts", "0", a}, {"-images", "all", a}, {"-nonsense"}} {
		if status, _, _ := call(bad...); status != 2 {
			t.Errorf("%v: status %d", bad, status)
		}
	}
	if status, out, _ := call("-version"); status != 0 || !strings.HasPrefix(out, "gofastmsbin ") {
		t.Errorf("version: %d %q", status, out)
	}
	// -o writes to a file.
	dest := filepath.Join(dir, "out.json")
	if status, out, _ := call("-o", dest, a); status != 0 || out != "" {
		t.Errorf("-o: %d %q", status, out)
	}
	if data, err := os.ReadFile(dest); err != nil || json.Unmarshal(data, &doc) != nil {
		t.Errorf("-o: %v", err)
	}
}

// docx is a small Word document in the Office Open XML format, written
// here as the zip package it is.
func docx(t *testing.T, text string) []byte {
	t.Helper()
	return docxOf(t, `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>`+text+`</w:t></w:r></w:p></w:body></w:document>`)
}

// docxOf is a small Word document whose body part is document, as
// written.
func docxOf(t *testing.T, document string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   document,
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The command reads the files embedded in a document: one of the binary
// formats with this library, an Office Open XML file with go-fast-ooxml,
// told apart by their first bytes; anything else is listed.
func TestCommandReadsEmbeddedFiles(t *testing.T) {
	inner := msbintest.WordStreams(msbintest.DocFile{Main: []msbintest.DocPara{{Text: "In the binary format."}}})
	streams := msbintest.WordStreams(msbintest.DocFile{Main: []msbintest.DocPara{{Text: "The outer document."}}})
	streams["ObjectPool/_1000000001/Package"] = docx(t, "In the newer format.")
	streams["ObjectPool/_1000000002/WordDocument"] = inner["WordDocument"]
	streams["ObjectPool/_1000000002/1Table"] = inner["1Table"]
	streams["ObjectPool/_1000000003/CONTENTS"] = []byte("%PDF-1.4 not an Office file")
	path := filepath.Join(t.TempDir(), "outer.doc")
	if err := os.WriteFile(path, cfbtest.Compound(streams), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if status := run(context.Background(), []string{"-quiet", path}, &out, &errs); status != 0 {
		t.Fatalf("status %d: %s", status, errs.String())
	}
	var doc gofastcore.Document
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Children) != 3 {
		t.Fatalf("%d children", len(doc.Children))
	}
	text := func(d *gofastcore.Document) string {
		if len(d.Parts) == 0 || len(d.Parts[0].Blocks) == 0 {
			return ""
		}
		return d.Parts[0].Blocks[0].Text
	}
	if c := doc.Children[0]; c.Source.Format != "docx" || text(c) != "In the newer format." {
		t.Errorf("the Office Open XML file: %+v %q %+v", c.Source, text(c), c.Warnings)
	}
	if c := doc.Children[1]; c.Source.Format != "doc" || text(c) != "In the binary format." {
		t.Errorf("the binary file: %+v %q %+v", c.Source, text(c), c.Warnings)
	}
	if c := doc.Children[2]; len(c.Parts) != 0 || len(c.Warnings) == 0 || c.Warnings[0].Code != gofastcore.WarnChildUnsupported {
		t.Errorf("the other file: %+v %+v", c.Source, c.Warnings)
	}
}

// An Office Open XML file embedded in a document is read past a document
// type declaration in its body, and says so: one before the root element
// that declares an entity (an internal subset) is passed over, and its
// entity is not expanded; one out of place, inside the root element, is
// passed over where it is and counted as XML that breaks a rule. Both
// are input.repaired in go-fast-core's words. With go-fast-ooxml v0.14.0
// (go-fast-core v0.6.1) the body stopped at the declaration, with no
// warning: the first file gave no text, the second its first paragraph.
func TestCommandReadsEmbeddedFilesPastADoctype(t *testing.T) {
	const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	streams := msbintest.WordStreams(msbintest.DocFile{Main: []msbintest.DocPara{{Text: "The outer document."}}})
	streams["ObjectPool/_1000000001/Package"] = docxOf(t, `<?xml version="1.0"?><!DOCTYPE w:document [<!ENTITY e "expanded">]><w:document `+w+`><w:body><w:p><w:r><w:t>Before &e; after.</w:t></w:r></w:p><w:p><w:r><w:t>The second paragraph.</w:t></w:r></w:p></w:body></w:document>`)
	streams["ObjectPool/_1000000002/Package"] = docxOf(t, `<?xml version="1.0"?><w:document `+w+`><w:body><w:p><w:r><w:t>The first paragraph.</w:t></w:r></w:p><!DOCTYPE w:document><w:p><w:r><w:t>The second paragraph.</w:t></w:r></w:p></w:body></w:document>`)
	path := filepath.Join(t.TempDir(), "outer.doc")
	if err := os.WriteFile(path, cfbtest.Compound(streams), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if status := run(context.Background(), []string{"-quiet", path}, &out, &errs); status != 0 {
		t.Fatalf("status %d: %s", status, errs.String())
	}
	var doc gofastcore.Document
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Children) != 2 {
		t.Fatalf("%d children", len(doc.Children))
	}
	for i, c := range []struct{ first, repaired string }{
		{"Before &e; after.", xmlscan.InternalSubsetMessage(1)},
		{"The first paragraph.", "out of place"},
	} {
		d := doc.Children[i]
		var texts []string
		for _, p := range d.Parts {
			for _, b := range p.Blocks {
				texts = append(texts, b.Text)
			}
		}
		if want := []string{c.first, "The second paragraph."}; fmt.Sprint(texts) != fmt.Sprint(want) {
			t.Errorf("child %d: text %q, want %q (warnings %+v)", i+1, texts, want, d.Warnings)
		}
		repaired := false
		for _, w := range d.Warnings {
			if w.Code == gofastcore.WarnPartFailed {
				t.Errorf("child %d: %+v", i+1, w)
			}
			if w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, c.repaired) {
				repaired = true
			}
		}
		if !repaired {
			t.Errorf("child %d: no input.repaired saying %q: %+v", i+1, c.repaired, d.Warnings)
		}
	}
}

// -unused-masters reads the masters no slide follows, into the stored
// part; without it they are not read.
func TestUnusedMastersFlag(t *testing.T) {
	const masterID = 0x80000000
	shape := func(text string) []byte {
		return msbintest.PPTShapes(msbintest.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: msbintest.PPTText(4, text)}.Bytes())
	}
	objects := map[uint32][]byte{
		1: msbintest.PPTContainer(msbintest.PPTDocument, 0, msbintest.PPTDocumentAtom(5760, 4320, 1, false),
			msbintest.PPTContainer(msbintest.PPTSlideList, 1, msbintest.PPTSlidePersist(2, masterID), msbintest.PPTSlidePersist(3, masterID+1)),
			msbintest.PPTContainer(msbintest.PPTSlideList, 0, msbintest.PPTSlidePersist(10, 256), msbintest.PPTText(0, "One"))),
		2:  msbintest.PPTContainer(msbintest.PPTMainMaster, 0, msbintest.PPTSlideAtom(1, 0, 0, false), shape("Used master")),
		3:  msbintest.PPTContainer(msbintest.PPTMainMaster, 0, msbintest.PPTSlideAtom(1, 0, 0, false), shape("Spare master"), msbintest.PPTCString(2, "Spare Design")),
		10: msbintest.PPTContainer(msbintest.PPTSlide, 0, msbintest.PPTSlideAtom(1, masterID, 0, true), msbintest.PPTShapes()),
	}
	var f msbintest.PPTFile
	f.Edit(1, objects)
	path := filepath.Join(t.TempDir(), "spare.ppt")
	os.WriteFile(path, cfbtest.Compound(f.Streams()), 0o600)
	for _, on := range []bool{false, true} {
		args := []string{"-quiet", path}
		if on {
			args = append([]string{"-unused-masters"}, args...)
		}
		var out, errs bytes.Buffer
		if status := run(context.Background(), args, &out, &errs); status != 0 {
			t.Fatalf("%v: status %d, %s", args, status, errs.String())
		}
		var doc gofastcore.Document
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		got := len(doc.Parts) == 2 && len(doc.Parts[1].Blocks) == 1 && doc.Parts[1].Blocks[0].Text == "Spare master" &&
			doc.Parts[1].Blocks[0].Attrs[gofastcore.AttrStored] == gofastcore.StoredMaster && doc.Parts[1].Blocks[0].Attrs[gofastcore.AttrName] == "Spare Design"
		if got != on || !on && len(doc.Parts) != 1 {
			t.Errorf("-unused-masters %v: parts %+v", on, doc.Parts)
		}
	}
}
