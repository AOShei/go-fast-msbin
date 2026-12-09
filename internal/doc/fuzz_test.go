package doc

import (
	"testing"

	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// fuzzStreams are the streams of a Word document for the seeds: its
// WordDocument stream, its table stream, and the file information block.
func fuzzStreams(d t.DocFile, tb testing.TB) (word, table []byte, f *fib) {
	streams := t.WordStreams(d)
	word, table = streams["WordDocument"], streams["1Table"]
	f, err := readFIB(word)
	if err != nil {
		tb.Fatal(err)
	}
	return word, table, f
}

// fuzzDoc is a document whose structures are the seeds: two pieces of
// text, styles, paragraph and character properties, sections.
func fuzzDoc() t.DocFile {
	hidden, bold := t.Sprm(0x083C, 1), t.Sprm(0x0835, 1)
	return t.DocFile{
		Styles: []t.DocStyle{{Name: "Normal", Base: 0x0FFF}, {Name: "heading 1", Base: 0, Papx: t.Sprm(0x2640, 0), Chpx: bold}},
		Main: []t.DocPara{
			{Text: "A heading", Style: 1},
			{Text: "Plain, hidden and bold.", Runs: []t.DocRun{{Len: 7}, {Len: 7, Chpx: hidden}, {Len: 9, Chpx: bold}}},
			{Text: "In a cell", Mark: 7, Papx: t.Sprm(0x2416, 1)},
			{Text: "", Mark: 7, Papx: t.Cat(t.Sprm(0x2416, 1), t.Sprm(0x2417, 1), t.Sprm(0xD608, 0x0B, 0, 1, 0, 0, 0, 0x10, 0x27, 0, 0, 0, 0))},
		},
		Headers:  [][]t.DocPara{nil, {{Text: "Odd"}}, nil, nil, {{Text: "First"}}, nil},
		Sections: []t.DocSection{{CP: 0, Sepx: t.Cat(t.Sprm(0x300A, 1), t.Sprm(0x3005, 2))}},
		Dop:      []byte{1, 0},
	}
}

// FuzzPieces reads any piece table over a stream of any length: the
// pieces it gives lie in the stream and in order, and every character
// of them can be looked up.
func FuzzPieces(f *testing.F) {
	word, table, fb := fuzzStreams(fuzzDoc(), f)
	f.Add(fb.part(table, fcClx), len(word), false)
	narrow := fuzzDoc()
	narrow.Narrow = true
	word, table, fb = fuzzStreams(narrow, f)
	f.Add(fb.part(table, fcClx), len(word), false)
	// Property modifiers before the table, and pieces out of order.
	f.Add(t.Cat([]byte{1, 3, 0}, t.Sprm(0x0835, 1)[:3], []byte{2}, t.U32(28), t.U32(0, 10, 5, 20), t.U16(0), t.U32(0x800), t.U16(0), t.U16(0), t.U32(0x40001000), t.U16(0), t.U16(0), t.U32(0x900), t.U16(0)), 0x1000, false)
	f.Add(t.Cat([]byte{2}, t.U32(16), t.U32(0, 100), t.U16(0), t.U32(0x400), t.U16(0)), 0x500, true)
	f.Fuzz(func(tt *testing.T, clx []byte, size int, bytes bool) {
		size = min(max(size, 0), 1<<16)
		pieces, _, _ := readPieces(clx, int64(size), bytes)
		txt := text{stream: make([]byte, size), pieces: pieces}
		for i := range pieces {
			p := &pieces[i]
			if p.n <= 0 || p.fc < 0 || p.fcOf(p.end()) > int64(size) {
				tt.Fatalf("piece %d outside the stream of %d bytes: %+v", i, size, *p)
			}
			if i > 0 && p.cp < pieces[i-1].end() {
				tt.Fatalf("piece %d out of order: %+v after %+v", i, *p, pieces[i-1])
			}
			// Each character of the piece, its first and last at least.
			for _, cp := range []int64{p.cp, p.cp + p.n/2, p.end() - 1} {
				if txt.find(cp) < 0 {
					tt.Fatalf("character %d of piece %d not found", cp, i)
				}
				if _, ok := txt.unit(cp); !ok {
					tt.Fatalf("character %d of piece %d not read", cp, i)
				}
			}
		}
	})
}

// FuzzProperties reads any lists of property modifiers (sprms) and the
// structures that hold them: the pages of paragraph and character
// properties a bin table points to, the style sheet, and the sections'
// properties. Each operand lies within its list.
func FuzzProperties(f *testing.F) {
	word, table, fb := fuzzStreams(fuzzDoc(), f)
	f.Add(t.Cat(t.Sprm(0x0835, 1), t.Sprm(0x2A3E, 1), t.Sprm(0x6A03, 1, 2, 3, 4), t.Sprm(0xD608, 0x0B, 0, 1, 0, 0, 0, 0x10, 0x27, 0, 0, 0, 0), t.Sprm(0xC615, 255, 1, 0, 0, 0, 0, 1, 0, 0, 0)),
		fb.part(table, fcPlcfBtePapx), fb.part(table, fcPlcfBteChpx), fb.part(table, fcStshf), fb.part(table, fcPlcfSed), word)
	f.Fuzz(func(tt *testing.T, grpprl, papx, chpx, styles, sections, stream []byte) {
		eachSprm(grpprl, func(op uint16, arg []byte) bool {
			if len(arg) > len(grpprl) {
				tt.Fatalf("an operand of %d bytes in a list of %d", len(arg), len(grpprl))
			}
			return true
		})
		pages := readBins(papx)
		runs := readBins(chpx)
		for fc := int64(0); fc < int64(len(stream)) && fc < 1<<12; fc += 1 + fc/7 {
			_, g := pages.papx(stream, fc)
			eachSprm(g, func(uint16, []byte) bool { return true })
			g, end := runs.chpx(stream, fc)
			eachSprm(g, func(uint16, []byte) bool { return true })
			if end <= fc {
				tt.Fatalf("a run at %d ends at %d", fc, end)
			}
		}
		st := readStyles(styles)
		for i := range st.styles {
			st.get(uint16(i))
		}
		st.get(0xFFFF)
		readSections(sections, stream)
	})
}

// FuzzMacros6 reads any command table of a Word 6/95 document: it never
// panics, and every macro it gives was declared by a descriptor that lies
// in the table.
func FuzzMacros6(f *testing.F) {
	code := []byte{1, 0, 0x64}
	for _, d := range []t.Word6Doc{
		{Lid: 0x0409, Text: "Body.\r", Macros: []t.Word6Macro{{Name: "AutoOpen", Desc: "Opens.", Code: code}, {Key: 9, Code: code}}},
		{Lid: 0x0409, Text: "Body.\r", MacroExtras: true, Macros: []t.Word6Macro{{Name: "AutoNew", Code: code}}},
		{Lid: 0x0409, Text: "Body.\r", Cmds: []byte{0xFF, 0x40}},
	} {
		f.Add(d.Stream())
	}
	f.Fuzz(func(tt *testing.T, stream []byte) {
		macros, _ := readMacros6(stream, 1252)
		if len(stream) < fib6Cmds+8 {
			if macros != nil {
				tt.Fatal(macros)
			}
			return
		}
		if lcb := int64(le.Uint32(stream[fib6Cmds+4:])); int64(len(macros))*24 > lcb {
			tt.Fatalf("%d macros in a table of %d bytes", len(macros), lcb)
		}
	})
}
