package gofastmsbin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-msbin"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A small file that stands for far more than it is costs memory in
// proportion to the limit it is read under, not to what it stands for:
// one shared string that a million cells show, objects and pictures kept
// compressed, counts and lengths that say more than the file holds, the
// same text named by every piece of a document, a formula that a sheet
// of cells shares, a master's text on every slide, and documents
// embedded in each other past the depth that is followed. Each input is
// made before it is measured; limittest.Check reads it under a low and a
// high limit.
func TestAmplification(tt *testing.T) {
	for _, c := range []amplifyCase{
		sharedStringCells(),
		presentationObject(),
		presentationChart(),
		presentationProject(),
		presentationPicture(),
		declaredWorkbook(),
		declaredObjectSize(),
		declaredRecordLength(),
		declaredWordText(),
		nestedPresentations(),
		wordPiecesRepeated(),
		sharedFormulaCells(),
		masterTextOnEverySlide(),
	} {
		tt.Logf("%s: input %d bytes, stands for %d MiB", c.name, len(c.data), c.stands>>20)
		limittest.Check(tt, limittest.Case{Name: c.name, Stands: c.stands, Run: func(limit int64) error {
			doc, err := extract(c.data, c.opts(limit))
			if err != nil {
				return err
			}
			if err := doc.Validate(); err != nil {
				return err
			}
			return c.check(doc)
		}})
	}
}

// amplifyCase is a case of TestAmplification: an input, what it stands
// for, the options of a run under a limit, and what is wrong with what
// was read, if anything.
type amplifyCase struct {
	name   string
	data   []byte
	stands int64
	opts   func(limit int64) *gofastcore.Options
	check  func(*gofastcore.Document) error
}

// limited is the check of a case whose limit is met: the document says
// so.
func limited(doc *gofastcore.Document) error {
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded {
			return nil
		}
	}
	return errors.New("no limit warning")
}

// onText and onDecoded are the options of a run under a limit on the
// text, and on what is decoded. A case about the text sets the limit on
// what is decoded to the same: that limit is what bounds the bytes held
// decompressed, and the text a document keeps is bounded by both.
func onText(limit int64) *gofastcore.Options {
	return &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}}
}

func onDecoded(limit int64) *gofastcore.Options {
	return &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}, Child: extractChild}
}

// extractChild reads an embedded file with this library, as a caller's
// child extractor would.
func extractChild(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
	return gofastmsbin.Extract(ctx, r, size, o)
}

// bomb is the content of an object or a picture that expands to many
// times the higher limit: zeros, zlib-compressed.
var bomb = limittest.Zeros(limittest.Ratio*limittest.High + 1)

// compressedStorage is an ExOleObjStg record that keeps zlib bytes, and
// says it expands to size.
func compressedStorage(size uint32, zlib []byte) []byte {
	return t.PPTAtom(0x1011, 1, t.Cat(t.U32(size), zlib)...)
}

// longText is a text of n bytes of words.
func longText(n int) string {
	return strings.Repeat("Lorem ipsum dolor sit amet. ", n/28+1)[:n]
}

// sstOf is the shared strings of a workbook that says it has count of
// them and holds the one string text, in eight-bit characters: the SST
// record and the CONTINUE records the text goes on into, each record as
// long as Excel writes them, and each CONTINUE with the byte of flags a
// string that goes on into one begins with.
func sstOf(count uint32, text string) []byte {
	const most = 8224 // the body of a record, at most
	body := t.Cat(t.U32(count, count), t.U16(uint16(len(text))), []byte{0}, []byte(text))
	out := t.Rec(0x00FC, body[:min(len(body), most)]...)
	for rest := body[min(len(body), most):]; len(rest) > 0; {
		n := min(len(rest), most-1)
		out = append(out, t.Rec(0x003C, append([]byte{0}, rest[:n]...)...)...)
		rest = rest[n:]
	}
	return out
}

// 1. One string of the shared strings, as long as a string can be,
// shown by a million cells: what is repeated is stored once, and the
// limit on the text stops it.
func sharedStringCells() amplifyCase {
	const rows, cols = 1 << 16, 16
	text := longText(0xFFFF)
	cells := make([]byte, 0, rows*cols*14)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cells = append(cells, t.LabelSST(uint16(r), uint16(c), xfGeneral, 0)...)
		}
	}
	data := book([][]byte{sstOf(1, text)}, t.Sheet{Name: "Data", Records: [][]byte{t.Dimensions(rows, cols), cells}})
	return amplifyCase{"one shared string in a million cells", data, int64(rows) * cols * int64(len(text)), onText, limited}
}

// pptOneSlide is a presentation of one slide whose shapes show the
// embedded objects with the given numbers, from 1; doc is records of the
// document, objects others by persist number.
func pptOneSlide(doc [][]byte, objects map[uint32][]byte, shown ...uint32) []byte {
	var shapes [][]byte
	for i, id := range shown {
		top := int16(100 + 600*i)
		shapes = append(shapes, t.PPTShape{Top: top, Left: 800, Right: 4000, Bottom: top + 500, Data: t.PPTExObjRef(id)}.Bytes())
	}
	return pptDeck{doc: doc, objects: objects, slides: []pptSlide{{layout: 1, shapes: shapes}}}.bytes()
}

// 2. An embedded object kept compressed (ExOleObjStg) that expands far
// past the limit on what is decoded, handed to a child extractor.
func presentationObject() amplifyCase {
	data := pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 0, 40))},
		map[uint32][]byte{40: compressedStorage(uint32(bomb.Len()), bomb.Zlib())}, 1)
	return amplifyCase{"a compressed embedded object", data, bomb.Len(), onDecoded, limited}
}

// The same as a Microsoft Graph chart, which is read with the slide that
// shows it.
func presentationChart() amplifyCase {
	data := pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 4, 40))},
		map[uint32][]byte{40: compressedStorage(uint32(bomb.Len()), bomb.Zlib())}, 1)
	return amplifyCase{"a compressed chart", data, bomb.Len(), onDecoded, limited}
}

// The same as the storage of the VBA project, which is read into the
// stored part.
func presentationProject() amplifyCase {
	data := pptOneSlide([][]byte{t.PPTVbaInfo(42)}, map[uint32][]byte{42: compressedStorage(uint32(bomb.Len()), bomb.Zlib())})
	return amplifyCase{"a compressed VBA project", data, bomb.Len(), onDecoded, limited}
}

// A picture the file keeps compressed, a metafile (EMF) in the Pictures
// stream, which is expanded where the bytes of pictures are asked for.
func presentationPicture() amplifyCase {
	z := bomb.Zlib()
	// The identifier; the metafile's header: its size expanded, its
	// bounds and size, its size compressed, deflate, no filter.
	head := t.Cat(make([]byte, 16), t.U32(uint32(bomb.Len())), make([]byte, 24), t.U32(uint32(len(z))), []byte{0, 0xFE})
	blip := t.Art(0, 0x3D4, 0xF01A, t.Cat(head, z)...)
	entry := t.Art(2, 2, 0xF007, t.Cat([]byte{2, 2}, make([]byte, 16), t.U16(0xFF), t.U32(uint32(len(blip)), 1, 0), make([]byte, 4))...)
	group := t.PPTContainer(t.PPTDrawingGroup, 0, t.ArtContainer(0xF000, t.Art(0, 0, 0xF006, make([]byte, 16)...), t.ArtContainer(0xF001, entry)))
	deck := pptDeck{doc: [][]byte{group}, slides: []pptSlide{{layout: 1, shapes: [][]byte{
		t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 1000, Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
	}}}}
	streams := deck.file().Streams()
	streams["Pictures"] = blip
	opts := func(limit int64) *gofastcore.Options {
		return &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
	}
	return amplifyCase{"a compressed picture", cfbtest.Compound(streams), bomb.Len(), opts, limited}
}

// 3. Counts and lengths that say far more than the file holds: what is
// made ready for them is bounded by the file and the limits, not by what
// they say.

// A workbook whose shared strings say there are 2^31 of them and hold
// one, whose sheet says its cells fill every row and column a sheet can
// have and merges them all, and which has one cell.
func declaredWorkbook() amplifyCase {
	const count = 1<<31 - 1
	data := book([][]byte{sstOf(count, "the one string")}, t.Sheet{Name: "Data", Records: [][]byte{
		t.Dimensions(0xFFFFFFFF, 0x100), t.MergeCells([4]uint16{0, 0xFFFF, 0, 0xFF}), t.LabelSST(0, 0, xfGeneral, 0),
	}})
	check := func(doc *gofastcore.Document) error {
		if got := rowsOf(doc); len(got) != 1 || len(got[0]) != 1 || got[0][0] != "the one string" {
			return fmt.Errorf("rows %.100q", got)
		}
		return nil
	}
	// Each string takes three bytes at least.
	return amplifyCase{"a workbook that says 2^31 strings and the whole sheet", data, 3 * count, onText, check}
}

// rowsOf gives the rows of the first table of the first part, or nil.
func rowsOf(doc *gofastcore.Document) [][]string {
	if len(doc.Parts) == 0 {
		return nil
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindTable {
			return b.Table.Rows
		}
	}
	return nil
}

// An embedded object kept compressed that says it expands to 4 GiB and
// expands to a small workbook: it is read.
func declaredObjectSize() amplifyCase {
	sheet := book([][]byte{t.SST(t.Plain("inside")...)}, t.Sheet{Name: "Data", Records: [][]byte{t.LabelSST(0, 0, xfGeneral, 0)}})
	stored := t.PPTStorage(sheet, true) // the size it says is in the four bytes after the header
	copy(stored[8:], t.U32(0xFFFFFFFF))
	data := pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 0, 40))}, map[uint32][]byte{40: stored}, 1)
	check := func(doc *gofastcore.Document) error {
		if len(doc.Children) != 1 || len(doc.Children[0].Parts) == 0 {
			return fmt.Errorf("children: %+v", doc.Children)
		}
		return nil
	}
	return amplifyCase{"an object that says it expands to 4 GiB", data, 1<<32 - 1, onDecoded, check}
}

// A presentation whose slide says it is 2 GiB long, in a stream of a few
// hundred bytes.
func declaredRecordLength() amplifyCase {
	deck := pptDeck{slides: []pptSlide{
		{layout: 1, shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, "first")}.Bytes()}},
		{layout: 1, shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, "second")}.Bytes()}},
	}}
	objects := deck.all()
	copy(objects[10][4:], t.U32(0x7FFFFFF0)) // the first slide's length
	var f t.PPTFile
	f.Edit(pptDoc, objects)
	check := func(doc *gofastcore.Document) error {
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				if strings.Contains(b.Text, "second") {
					return nil
				}
			}
		}
		return errors.New("the second slide was not read")
	}
	return amplifyCase{"a slide that says it is 2 GiB long", cfbtest.Compound(f.Streams()), 0x7FFFFFF0, onText, check}
}

// Where the file information block of a Word document says what is
// where (FibBase, FibRgLw97, FibRgFcLcb97, as msbintest writes them).
const (
	fibCcpText = 64 + 4*3   // the characters of the main text
	fibFcClx   = 154 + 8*33 // where the piece table is, and its length after
)

// setWordText makes the text of a Word document's streams the pieces
// given, each n characters from the character that piece i begins at, i
// times n: all from the place of the text the streams were written with.
// The main text is then their characters.
func setWordText(streams map[string][]byte, pieces int, n int64) {
	var cps, pcds []byte
	for i := 0; i <= pieces; i++ {
		cps = append(cps, t.U32(uint32(int64(i)*n))...)
	}
	for i := 0; i < pieces; i++ {
		pcds = append(pcds, t.Cat(t.U16(0), t.U32(0x0800), t.U16(0))...)
	}
	plc := t.Cat(cps, pcds)
	clx := t.Cat([]byte{2}, t.U32(uint32(len(plc))), plc)
	table := streams["1Table"]
	at := len(table)
	streams["1Table"] = append(table, clx...)
	word := streams["WordDocument"]
	copy(word[fibCcpText:], t.U32(uint32(int64(pieces)*n)))
	copy(word[fibFcClx:], t.U32(uint32(at), uint32(len(clx))))
}

// A Word document that says its main text is 2^31 characters, and whose
// one piece says so too, over a stream of a few kilobytes.
func declaredWordText() amplifyCase {
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{{Text: "A short text."}}})
	setWordText(streams, 1, 1<<31-1)
	check := func(doc *gofastcore.Document) error {
		if len(doc.Parts) == 0 || len(doc.Parts[0].Blocks) == 0 || !strings.Contains(doc.Parts[0].Blocks[0].Text, "A short text.") {
			return errors.New("the text was not read")
		}
		return nil
	}
	return amplifyCase{"a Word document that says 2^31 characters", cfbtest.Compound(streams), 2 * (1<<31 - 1), onText, check}
}

// 4. Presentations embedded in each other, seven deep, past the depth
// that is followed (Limits.MaxDepth, 4): each has an object that expands
// far past the limit, and then the next presentation, compressed.
func nestedPresentations() amplifyCase {
	const levels = 7
	big := limittest.Zeros(limittest.Ratio*limittest.High/(levels-2) + 1) // read on levels-2 of them, at most
	z := big.Zlib()
	var data []byte
	for i := 0; i < levels; i++ {
		list := [][]byte{t.PPTExObj(1, 0, 40)}
		objects := map[uint32][]byte{40: compressedStorage(uint32(big.Len()), z)}
		shown := []uint32{1}
		if data != nil {
			list = append(list, t.PPTExObj(2, 0, 41))
			objects[41] = t.PPTStorage(data, true)
			shown = append(shown, 2)
		}
		data = pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, list...)}, objects, shown...)
	}
	check := func(doc *gofastcore.Document) error {
		deepest, stopped := 0, false
		doc.Walk(func(d *gofastcore.Document, depth int) bool {
			deepest = max(deepest, depth)
			for _, w := range d.Warnings {
				stopped = stopped || w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, "MaxDepth")
			}
			return true
		})
		if !stopped {
			return fmt.Errorf("nothing says the depth limit was met; %d deep", deepest)
		}
		return limited(doc)
	}
	return amplifyCase{"presentations embedded seven deep", data, levels * big.Len(), onDecoded, check}
}

// 5. Other ways a small file says much more.

// A Word document whose pieces all name the same paragraph of the
// WordDocument stream: its text is that paragraph a hundred thousand
// times over. What is repeated is stored once; the limit on the text
// stops it.
func wordPiecesRepeated() amplifyCase {
	text := longText(16 << 10)
	streams := t.WordStreams(t.DocFile{Styles: docStyles, Main: []t.DocPara{{Text: text}}})
	n := int64(len(text) + 1) // with its mark
	pieces := int(limittest.Ratio*limittest.High/n) + 1
	setWordText(streams, pieces, n)
	return amplifyCase{"a Word paragraph named by every piece", cfbtest.Compound(streams), int64(pieces) * n, onText, limited}
}

// A formula shared by 53,000 cells, read back as text for each with
// Options.Cells: written once, in the ShrFmla record, in under a
// kilobyte, it reads back as 32 KB, the sum of 120 references to a sheet
// whose name is 255 characters long. Each cell is a Formula record of 31
// bytes that names it.
func sharedFormulaCells() amplifyCase {
	name := longText(255)
	var refs []byte
	for i := 0; i < 120; i++ {
		refs = append(refs, t.PtgRef3d(0, uint16(i), 0)...)
	}
	rgce := t.Cat(refs, t.PtgFuncVar(120, 4))
	const each = 120 * (255 + 2 + 1 + 5 + 1) // a reference and its comma
	cells := int(limittest.Ratio*limittest.High/each) + 1
	records := [][]byte{t.FormulaTokens(0, 0, xfGeneral, 1, t.PtgExp(0, 0)), t.ShrFmla(0, uint16(cells-1), 0, 0, rgce)}
	var more []byte
	for r := 1; r < cells; r++ {
		more = append(more, t.FormulaTokens(uint16(r), 0, xfGeneral, 1, t.PtgExp(0, 0))...)
	}
	records = append(records, more)
	links := [][]byte{t.SupBookSelf(2), t.ExternSheet([3]uint16{0, 1, 1})}
	data := book(links, t.Sheet{Name: "Main", Records: records}, t.Sheet{Name: name})
	opts := func(limit int64) *gofastcore.Options {
		return &gofastcore.Options{Cells: true, Limits: gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}}
	}
	return amplifyCase{"a formula shared by 53,000 cells", data, int64(cells) * each, opts, limited}
}

// A master with a text of 60 KB, which every one of 27,000 slides shows.
// What is repeated is stored once; the limit on the text stops it.
func masterTextOnEverySlide() amplifyCase {
	text := longText(60 << 10)
	slides := make([]pptSlide, limittest.Ratio*limittest.High/len(text)+1)
	for i := range slides {
		slides[i] = pptSlide{layout: 1}
	}
	data := pptDeck{
		master: [][]byte{t.PPTShapes(t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, text)}.Bytes())},
		slides: slides,
	}.bytes()
	return amplifyCase{"a master's text on every slide", data, int64(len(slides)) * int64(len(text)), onText, limited}
}
