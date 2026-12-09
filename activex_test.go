package gofastmsbin_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// activeWarning returns the message of the document's
// input.active_content warning, or "" for none.
func activeWarning(doc *gofastcore.Document) string {
	w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent)
	return w.Message
}

// handedNames returns a child extractor that notes the names of the files
// handed to it, and the names it noted.
func handedNames() (gofastcore.ChildFunc, *[]string) {
	var names []string
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		names = append(names, name)
		d := gofastcore.New("")
		d.Warn(gofastcore.SeverityWarning, gofastcore.WarnChildUnsupported, "not read by this test")
		return d, nil
	}, &names
}

// controlObj is an Obj record of a picture ([MS-XLS] FtCmo ot 8) whose
// FtPioGrbit has the given flags (fCtl 0x10: an ActiveX control; fPrstm
// 0x20: its state is in the Ctls stream, at pos, size bytes long, not
// in the storage MBD and pos in hex).
func controlObj(id uint16, flags uint16, pos, size uint32) []byte {
	fmla := make([]byte, 5)
	cb := 2 + len(fmla) + 4
	tail := t.U32(pos)
	if flags&0x20 != 0 {
		cb += 4
		tail = t.Cat(tail, t.U32(size))
	}
	pict := t.Cat(t.U16(0x0009, uint16(cb), uint16(len(fmla))), fmla, tail)
	return t.Rec(0x005D, t.Cat(t.U16(0x0015, 0x0012, 8, id, 0x6011), make([]byte, 12), t.U16(0x0008, 2, flags), pict, t.U16(0, 0))...)
}

// An ActiveX control of a workbook (an Obj record whose FtPioGrbit has
// fCtl) is active content, an "ActiveX control", as go-fast-ooxml counts
// an xl/activeX part and go-fast-rtf \objocx. The state of one with
// fPrstm is in the Ctls stream, which is handed on whole; that of one
// without, in its storage MBD, handed on as any embedded object. A
// picture that is no control is not counted.
func TestWorkbookActiveXControls(tt *testing.T) {
	sheet := [][]byte{
		t.Label(0, 0, xfGeneral, "Form"),
		t.MsoDrawing(t.ArtShape(1, 2, 2)), controlObj(1, 0x0010|0x0020, 0, 8),
		t.MsoDrawing(t.ArtShape(2, 4, 2)), controlObj(2, 0x0010|0x0020, 8, 4),
		t.MsoDrawing(t.ArtShape(3, 6, 2)), controlObj(3, 0x0010, 0xABCD, 0),
		t.MsoDrawing(t.ArtShape(4, 8, 2)), controlObj(4, 0, 0xABCE, 0),
	}
	stream := t.Workbook(append(append([][]byte(nil), styles...), t.DrawingGroup()), t.Sheet{Name: "Form", Records: sheet})
	file := cfbtest.Compound(map[string][]byte{"Workbook": stream, "Ctls": []byte("state.1.st.2"),
		"MBD0000ABCD/contents": []byte("state 3"), "MBD0000ABCD/\x01CompObj": make([]byte, 20),
		"MBD0000ABCE/CONTENTS": []byte("data"), "MBD0000ABCE/\x01Ole": make([]byte, 20)})
	child, names := handedNames()
	doc := mustExtract(tt, file, &gofastcore.Options{Child: child})
	if got, want := activeWarning(doc), "3 ActiveX controls; none of it is run"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	if got := strings.Join(*names, " "); !strings.Contains(" "+got+" ", " Ctls ") || len(*names) != 3 {
		tt.Errorf("handed on %q, want Ctls and the two storages", got)
	}
	for _, c := range doc.Children {
		if c.Source.Name == "Ctls" && (c.Source.Origin == nil || c.Source.Origin.Loc.Path != "Ctls") {
			tt.Errorf("Ctls origin %+v", c.Source.Origin)
		}
	}
	// With nobody to read it, it is listed.
	doc = mustExtract(tt, file, nil)
	listed := 0
	for _, c := range doc.Children {
		if c.Source.Name == "Ctls" && c.Source.Size == 12 {
			listed++
		}
	}
	if listed != 1 {
		tt.Errorf("children %+v", doc.Children)
	}
}

// An ActiveX control of a Word document is its object (a storage of
// ObjectPool) whose ObjInfo stream ([MS-DOC] ODT) has fOCX, whether a
// CONTROL field shows it or not: counted once, as go-fast-ooxml counts a
// word/activeX part, and handed on as any embedded object. A CONTROL
// field is not counted again, nor one with no such object.
func TestWordActiveXControls(tt *testing.T) {
	main := []t.DocPara{
		{Text: "\x13 CONTROL Forms.CommandButton.1 \\s \x14\x15"},
		{Text: "\x13 CONTROL Forms.CheckBox.1 \\s \x14\x15"},
		{Text: "plain"},
	}
	d := t.DocFile{Main: main, FieldTypes: []byte{0x57, 0x57}, Styles: docStyles}
	if got := activeWarning(mustExtract(tt, cfbtest.Compound(t.WordStreams(d)), nil)); got != "" {
		tt.Errorf("fields with no object: %q", got)
	}
	file := cfbtest.Compound(with(t.WordStreams(d), map[string][]byte{
		"ObjectPool/_1000000001/\x03ObjInfo": t.U16(0x1200, 0),
		"ObjectPool/_1000000001/\x03OCXNAME": []byte("C\x00o\x00m\x00m\x00a\x00n\x00d\x00\x00\x00"),
		"ObjectPool/_1000000001/contents":    []byte("state of the button"),
		"ObjectPool/_1000000002/\x03ObjInfo": t.U16(0x1200, 0),
		"ObjectPool/_1000000002/contents":    []byte("state of the box"),
		"ObjectPool/_1000000003/\x03ObjInfo": t.U16(0x3200, 0),
		"ObjectPool/_1000000003/\x03OCXDATA": []byte("state in a stream"),
		// An object that is no control.
		"ObjectPool/_1000000004/\x03ObjInfo": t.U16(0x0200, 0),
		"ObjectPool/_1000000004/CONTENTS":    []byte("%PDF-1.4 a document"),
	}))
	child, names := handedNames()
	doc := mustExtract(tt, file, &gofastcore.Options{Child: child})
	if got, want := activeWarning(doc), "3 ActiveX controls; none of it is run"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	if len(*names) != 4 {
		tt.Errorf("handed on %q", *names)
	}
}

// An ActiveX control of a presentation (an ExControlContainer of its list
// of objects, [MS-PPT] 2.10.10, RT_ExternalOleControl 0x0FEE and
// RT_ExternalOleControlAtom 0x0FFB in 2.13.24) is active content; the
// storage of its state, which its ExOleObjAtom names, is handed on as
// any embedded object's.
func TestPresentationActiveXControls(tt *testing.T) {
	book := cfbtest.Compound(map[string][]byte{"contents": []byte("state of the control")})
	control := func(id, persist uint32) []byte {
		return t.PPTContainer(0x0FEE, 0, t.PPTAtom(0x0FFB, 0, t.U32(256)...), t.PPTAtom(0x0FC3, 1, t.U32(1, 0, id, 0, persist, 0)...))
	}
	data := pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, control(1, 41), t.PPTExObj(2, 3, 42), control(3, 43))},
		map[uint32][]byte{41: t.PPTStorage(book, false), 42: t.PPTStorage(book, false), 43: t.PPTStorage(book, true)}, 1, 2, 3)
	child, names := handedNames()
	doc := mustExtract(tt, data, &gofastcore.Options{Child: child})
	if got, want := activeWarning(doc), "2 ActiveX controls; none of it is run"; got != want {
		tt.Errorf("got %q, want %q", got, want)
	}
	if len(*names) != 3 {
		tt.Errorf("handed on %q", *names)
	}
}
