package gofastmsbin_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// owned is a child extractor that records, by name, whether each file
// was handed over as bytes the child may keep (go-fast-core's
// OwnedBytes), and checks that those bytes are the file's.
func owned(tt *testing.T, got map[string]bool) gofastcore.ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		b, ok := gofastcore.BytesOf(r, size)
		got[name] = ok
		if ok {
			read := make([]byte, size)
			if n, _ := r.ReadAt(read, 0); int64(n) != size || !bytes.Equal(read, b) {
				tt.Errorf("%s: the bytes handed over are not what is read", name)
			}
		}
		return nil, gofastcore.ErrUnsupported
	}
}

// The objects of a Word file are read into buffers of their own and
// handed over: a packaged file, a stream as it is, a storage written out
// as a compound file.
func TestOwnedObjectsWord(tt *testing.T) {
	streams := with(wordFile(), map[string][]byte{
		"ObjectPool/_1000000001/\x01Ole10Native": packaged("notes.txt", `C:\notes.txt`, []byte("the text of the notes")),
		"ObjectPool/_1000000002/Package":         []byte("PK\x03\x04 a package"),
		"ObjectPool/_1000000003/Workbook":        bookFile()["Workbook"],
		"ObjectPool/_1000000005/CONTENTS":        []byte("%PDF-1.4 a document"),
	})
	got := map[string]bool{}
	doc := mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Child: owned(tt, got)})
	if len(doc.Children) != 4 || len(got) != 4 {
		tt.Fatalf("%d children, handed on %v", len(doc.Children), got)
	}
	for name, ok := range got {
		if !ok {
			tt.Errorf("%s: not handed over as owned bytes", name)
		}
	}
}

// The objects of a presentation are handed over whether they were
// expanded for the call or are records of the presentation's stream,
// which is read into a buffer of its own.
func TestOwnedObjectsPresentation(tt *testing.T) {
	book := cfbtest.Compound(map[string][]byte{"Workbook": t.Cat(t.BOF(0x0005), t.EOF())})
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 3, 41), t.PPTExObj(2, 3, 42))},
		// 41 is stored as it is, 42 compressed.
		objects: map[uint32][]byte{41: t.PPTStorage(book, false), 42: t.PPTStorage(book, true)},
		slides: []pptSlide{{
			shapes: [][]byte{
				t.PPTShape{Top: 800, Left: 800, Right: 4000, Bottom: 3200, Data: t.PPTExObjRef(1)}.Bytes(),
				t.PPTShape{Top: 3300, Left: 800, Right: 4000, Bottom: 4000, Data: t.PPTExObjRef(2)}.Bytes(),
			},
			layout: 1,
		}},
	}
	got := map[string]bool{}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Child: owned(tt, got)})
	var names []string
	for _, c := range doc.Children {
		names = append(names, c.Source.Name)
	}
	if strings.Join(names, " ") != "object41.xls object42.xls" || len(got) != 2 {
		tt.Fatalf("children %v, handed on %v", names, got)
	}
	for name, ok := range got {
		if !ok {
			tt.Errorf("%s: not handed over as owned bytes", name)
		}
	}
}
