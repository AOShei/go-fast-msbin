package msbintest

import (
	"encoding/binary"
	"strconv"
	"strings"
	"unicode/utf16"
)

// This file writes Word documents ([MS-DOC]) for the tests, on its own
// from the published description: the file information block, the text,
// the pages of properties, the style sheet and the piece table.

// Sprm is one change to a property: its code and its operand.
func Sprm(op uint16, arg ...byte) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, op), arg...)
}

// DocRun is a run of characters of a paragraph: how many, and their
// changes to the properties.
type DocRun struct {
	Len  int
	Chpx []byte
}

// DocPara is a paragraph: its text, the character that ends it (a
// paragraph mark if zero; 0x07 for the end of a cell or of a row), its
// style, its changes to the style, and its runs (one run of all its text
// if nil). The characters 0x02 (a note's number), 0x13, 0x14 and 0x15
// (the marks of a field) are made special.
type DocPara struct {
	Text  string
	Mark  byte
	Style uint16
	Papx  []byte
	Runs  []DocRun
	// MarkChpx is the changes to the properties of the mark that ends
	// the paragraph.
	MarkChpx []byte
}

// DocStyle is a style: its name, the style it is based on (0x0FFF for
// none), and its changes to a paragraph's and its characters' properties.
// Kind is 1 for a paragraph style (the default) and 2 for a character
// style.
// DocAnchor is where a shape is anchored: the character of the main
// text, and the shape's number.
type DocAnchor struct {
	CP    int
	Shape uint32
}

type DocStyle struct {
	Name string
	Base uint16
	Kind uint16
	Papx []byte
	Chpx []byte
}

// DocFile is a Word document: its styles by number, its main text, and
// the texts of its footnotes, each referred to by a character 0x02 in
// the main text, in order.
type DocFile struct {
	Styles []DocStyle
	// Lists and ListOverrides are the list table with its levels
	// (PlfLst) and the overrides that paragraphs name (PlfLfo), as they
	// stand in the table stream.
	Lists, ListOverrides []byte
	Main                 []DocPara
	Footnotes            [][]DocPara
	// Header is the paragraphs of the header of the odd pages of the
	// first section.
	Header []DocPara
	// Headers, where Header is nil, is the stories of headers and
	// footers after the six that are the lines above notes: for each
	// section, the header of even pages, of odd pages, the footers of
	// both, and the header and footer of the first page. A story with no
	// paragraphs is empty.
	Headers [][]DocPara
	// Sections is where each section begins in the main text and its
	// properties; none writes no section table.
	Sections []DocSection
	// Dop is the document's properties (a Dop), if it is to have them.
	Dop []byte
	// FieldTypes and FtnFieldTypes, where not nil, write the field table
	// of the main text and of the footnotes (Plcfld, [MS-DOC] 2.8.25):
	// the type number (flt) of each field, in the order the marks that
	// begin them (0x13) come in the story. A field past the list has
	// type 0x01, not a known type.
	FieldTypes, FtnFieldTypes []byte
	// Drawing is the drawing layer as the table stream keeps it: the
	// group of drawings, then each drawing after a byte that says which
	// it is. Anchors says where its shapes are anchored in the main
	// text, and TextBoxes holds the text of its text boxes, in order.
	Drawing   []byte
	Anchors   []DocAnchor
	TextBoxes [][]DocPara
	// HdrAnchors says where the shapes of the drawing of the headers are
	// anchored, by the character counted from the start of the headers'
	// text (the first of the stories of Header or Headers), and
	// HdrTextBoxes holds the text of the text boxes of the headers.
	HdrAnchors   []DocAnchor
	HdrTextBoxes [][]DocPara
	// Narrow writes the text one byte to a character, which every
	// character of it must fit.
	Narrow bool
	// Reserve leaves so many bytes free at the start of the table
	// stream.
	Reserve int
	// Pieces parts the text into pieces, as a file saved fast has it:
	// each from the character it gives, counted over all the stories
	// (the first from 0), with the property modifier of its Pcd. None
	// writes one piece with none.
	Pieces []DocPiece
	// Prcs is the lists of changes that a piece's Prm1 names by number,
	// written before the piece table.
	Prcs [][]byte
	// Comments are the comments, each referred to by a character 0x05 in
	// the main text, in order; CommentDates writes their dates (the
	// AtrdExtra of Word 2002 and later).
	Comments     []DocComment
	CommentDates bool
	// MoreAuthors writes so many more names of comment authors, empty,
	// after those of Comments.
	MoreAuthors int
	// Glossary makes the document a glossary document (fGlsy): its main
	// text is AutoText items, named by GlossaryNames with their kinds
	// (LEGOXTR_V11's flego: 0 AutoText, 0x0A AutoCorrect), each from the
	// character GlossaryCPs gives (one more than the names, then the
	// position that is ignored). Template turns its streams into a
	// template's.
	GlossaryNames []string
	GlossaryKinds []byte
	GlossaryCPs   []int
}

// DocComment is a comment: its author, its date as a DTTM, its text.
type DocComment struct {
	Author string
	Date   uint32
	Text   []DocPara
}

// DocPiece is a piece of the text: the character it begins at and its
// property modifier (a Prm, [MS-DOC] 2.9.213): a Prm0, a single change
// (bit 0 clear, the change's number in bits 1 to 7 and its operand in
// bits 8 to 15), or a Prm1, the number of a list of Prcs (bit 0 set, the
// number in bits 1 to 15).
type DocPiece struct {
	CP  int
	Prm uint16
}

const (
	docTextAt = 0x0800 // where the text begins in the WordDocument stream
	docPage   = 512
)

// DocSection is a section: the character of the main text it begins at,
// and its changes to the properties of a section (sprms).
type DocSection struct {
	CP   int
	Sepx []byte
}

type docRunAt struct {
	end  int // the character after its last, counted over all stories
	data []byte
}

// WordStreams returns the streams of the document: WordDocument and
// 1Table, and Data where a paragraph's properties are too long for a
// page of them.
func WordStreams(d DocFile) map[string][]byte {
	le := binary.LittleEndian
	var units []uint16
	var paras, runs []docRunAt
	var huge []byte // the Data stream: paragraph properties too long for a page
	width := 2
	if d.Narrow {
		width = 1
	}
	story := func(list []DocPara) {
		for _, p := range list {
			text := utf16.Encode([]rune(p.Text))
			start := len(units)
			units = append(units, text...)
			mark := p.Mark
			if mark == 0 {
				mark = 0x0D
			}
			units = append(units, uint16(mark))
			papx := p.Papx
			if len(papx) > 400 {
				// Too long for a page of properties: kept in the Data
				// stream after its length, and the page says where.
				at := len(huge)
				huge = append(le.AppendUint16(huge, uint16(len(papx))), papx...)
				papx = Sprm(0x6646, byte(at), byte(at>>8), byte(at>>16), byte(at>>24))
			}
			paras = append(paras, docRunAt{len(units), append(U16(p.Style), papx...)})
			// The runs: as given, with the special characters apart.
			given := p.Runs
			if given == nil {
				given = []DocRun{{Len: len(text)}}
			}
			at := start
			for _, run := range given {
				for k := 0; k < run.Len; {
					special := func(u uint16) bool { return u == 0x02 || u == 0x05 || u == 0x13 || u == 0x14 || u == 0x15 }
					j := k
					if special(text[at-start+k]) {
						j = k + 1
						runs = append(runs, docRunAt{at + j, append(append([]byte(nil), run.Chpx...), Sprm(0x0855, 1)...)})
					} else {
						for j < run.Len && !special(text[at-start+j]) {
							j++
						}
						runs = append(runs, docRunAt{at + j, run.Chpx})
					}
					k = j
				}
				at += run.Len
			}
			runs = append(runs, docRunAt{len(units), p.MarkChpx}) // the mark
		}
	}
	story(d.Main)
	ccpText := len(units)
	var noteStarts []int
	for _, note := range d.Footnotes {
		noteStarts = append(noteStarts, len(units)-ccpText)
		story(note)
	}
	ccpFtn := len(units) - ccpText
	if ccpFtn > 0 {
		noteStarts = append(noteStarts, ccpFtn, ccpFtn+1) // the end of the last, and of the story
	}
	// The headers: six stories that are the lines above the notes, then
	// six for the section, of which the second is the odd pages' header.
	ccpHdd := 0
	var hdd []byte
	if len(d.Header) > 0 {
		start := len(units)
		story(d.Header)
		units = append(units, 0x0D) // the story's own end
		paras = append(paras, docRunAt{len(units), U16(0)})
		runs = append(runs, docRunAt{len(units), nil})
		ccpHdd = len(units) - start
		at := []uint32{0, 0, 0, 0, 0, 0, 0, 0, uint32(ccpHdd - 1), uint32(ccpHdd - 1), uint32(ccpHdd - 1), uint32(ccpHdd - 1), uint32(ccpHdd - 1), uint32(ccpHdd)}
		hdd = U32(at...)
	} else if len(d.Headers) > 0 {
		start := len(units)
		at := []uint32{0, 0, 0, 0, 0, 0}
		for _, h := range d.Headers {
			at = append(at, uint32(len(units)-start))
			story(h)
		}
		units = append(units, 0x0D) // the story's own end
		paras = append(paras, docRunAt{len(units), U16(0)})
		runs = append(runs, docRunAt{len(units), nil})
		ccpHdd = len(units) - start
		hdd = U32(append(at, uint32(ccpHdd-1), uint32(ccpHdd))...)
	}
	// The comments, each a story, referred to by a character 0x05 of the
	// main text each, in order.
	var atnStarts []int
	atnFrom := len(units)
	for _, c := range d.Comments {
		atnStarts = append(atnStarts, len(units)-atnFrom)
		story(c.Text)
	}
	ccpAtn := len(units) - atnFrom
	if ccpAtn > 0 {
		atnStarts = append(atnStarts, ccpAtn, ccpAtn+1)
	}
	// The text boxes, of the main text and then of the headers: each a
	// story, and one character after the last.
	boxes := func(list [][]DocPara) (ccp int, plc []byte) {
		if len(list) == 0 {
			return 0, nil
		}
		start := len(units)
		var at []uint32
		for _, box := range list {
			at = append(at, uint32(len(units)-start))
			story(box)
		}
		units = append(units, 0x0D)
		paras = append(paras, docRunAt{len(units), U16(0)})
		runs = append(runs, docRunAt{len(units), nil})
		ccp = len(units) - start
		at = append(at, uint32(ccp-1), uint32(ccp))
		return ccp, append(U32(at...), make([]byte, 22*(len(at)-1))...)
	}
	ccpTxbx, txbx := boxes(d.TextBoxes)
	ccpHdrTxbx, hdrTxbx := boxes(d.HdrTextBoxes)
	// Where the footnotes and the comments are referred to.
	var refs, atnRefs []int
	for i := 0; i < ccpText; i++ {
		switch units[i] {
		case 0x02:
			refs = append(refs, i)
		case 0x05:
			atnRefs = append(atnRefs, i)
		}
	}

	word := make([]byte, docTextAt)
	for _, u := range units {
		if d.Narrow {
			word = append(word, byte(u))
		} else {
			word = le.AppendUint16(word, u)
		}
	}
	fcOf := func(cp int) uint32 { return uint32(docTextAt + width*cp) }
	for len(word)%docPage != 0 {
		word = append(word, 0)
	}
	// Pages of properties: as many runs to a page as fit.
	pages := func(list []docRunAt, papx bool) (bte []byte) {
		var fcs, pns []uint32
		start := 0
		for i := 0; i < len(list); {
			page := make([]byte, docPage)
			entry := 1 // bytes of an entry beside its position
			if papx {
				entry = 13
			}
			top := docPage - 1
			n := 0
			var rgfc, rgb []byte
			rgfc = le.AppendUint32(rgfc, fcOf(start))
			for i+n < len(list) {
				data := list[i+n].data
				var stored []byte
				if papx {
					if len(data)%2 == 0 {
						stored = append([]byte{0, byte(len(data) / 2)}, data...) // a length of pairs after a zero
					} else {
						stored = append([]byte{byte((len(data) + 1) / 2)}, data...)
					}
				} else if len(data) > 0 {
					stored = append([]byte{byte(len(data))}, data...)
				}
				at := 0
				if len(stored) > 0 {
					at = (top - len(stored)) &^ 1
				}
				if 4*(n+2)+entry*(n+1) > min(at, top)-1 && n > 0 || len(stored) > 0 && at < 4*(n+2)+entry*(n+1) {
					break
				}
				if len(stored) > 0 {
					copy(page[at:], stored)
					top = at
				}
				b := make([]byte, entry)
				b[0] = byte(at / 2)
				rgb = append(rgb, b...)
				rgfc = le.AppendUint32(rgfc, fcOf(list[i+n].end))
				n++
			}
			if n == 0 {
				panic("msbintest: properties too long for a page")
			}
			copy(page, rgfc)
			copy(page[len(rgfc):], rgb)
			page[docPage-1] = byte(n)
			fcs = append(fcs, fcOf(start))
			pns = append(pns, uint32(len(word)/docPage))
			word = append(word, page...)
			start = list[i+n-1].end
			i += n
		}
		fcs = append(fcs, fcOf(start))
		return append(U32(fcs...), U32(pns...)...)
	}
	btePapx := pages(paras, true)
	bteChpx := pages(runs, false)
	// The sections: their properties in the WordDocument stream, and a
	// table that says where each begins and where its properties are.
	var plcfSed []byte
	if len(d.Sections) > 0 {
		var cps, seds []byte
		for _, sec := range d.Sections {
			cps = append(cps, U32(uint32(sec.CP))...)
			at := uint32(0xFFFFFFFF)
			if len(sec.Sepx) > 0 {
				at = uint32(len(word))
				word = append(append(word, U16(uint16(len(sec.Sepx)))...), sec.Sepx...)
			}
			seds = append(seds, Cat(U16(0), U32(at), U16(0), U32(0))...)
		}
		plcfSed = Cat(cps, U32(uint32(ccpText)), seds)
	}

	// The table stream.
	// What an encrypted document says of its encryption is at the start
	// of the table stream; room is left for it.
	table := make([]byte, d.Reserve)
	pairs := 93
	if len(d.Comments) > 0 {
		pairs = 113 // up to FibRgFcLcb2002's fcAtrdExtra
	}
	fc, lcb := make([]uint32, pairs), make([]uint32, pairs)
	put := func(index int, data []byte) {
		if len(data) == 0 {
			return
		}
		fc[index], lcb[index] = uint32(len(table)), uint32(len(data))
		table = append(table, data...)
	}
	// The style sheet.
	stsh := Cat(U16(18), U16(uint16(len(d.Styles)), 10, 1, 0, 0, 0, 0, 0, 0))
	for _, s := range d.Styles {
		if s.Name == "" {
			stsh = append(stsh, U16(0)...)
			continue
		}
		kind := s.Kind
		if kind == 0 {
			kind = 1
		}
		name := utf16.Encode([]rune(s.Name))
		std := Cat(U16(0x0FFE, kind|s.Base<<4, 0, 0, 0), U16(uint16(len(name))), U16(name...), U16(0))
		upx := func(data []byte) {
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(std, append(U16(uint16(len(data))), data...)...)
		}
		if kind == 1 {
			le.PutUint16(std[4:], 2) // two lists of changes
			upx(append(U16(0), s.Papx...))
			upx(s.Chpx)
		} else {
			le.PutUint16(std[4:], 1)
			upx(s.Chpx)
		}
		stsh = append(stsh, append(U16(uint16(len(std))), std...)...)
	}
	put(1, stsh)
	if len(refs) > 0 {
		ref := U32()
		for _, r := range refs {
			ref = append(ref, U32(uint32(r))...)
		}
		ref = append(ref, U32(uint32(ccpText))...)
		for range refs {
			ref = append(ref, U16(1)...) // numbered by the program
		}
		put(2, ref)
		var txt []byte
		for _, s := range noteStarts {
			txt = append(txt, U32(uint32(s))...)
		}
		put(3, txt)
	}
	put(6, plcfSed)
	put(11, hdd)
	if len(d.Comments) > 0 {
		// Their references, each with an ATRDPre10 of 30 bytes whose
		// ibst (bytes 20-21) names its author; their texts; the authors;
		// and an ATRDPost10 of 18 bytes each, whose DTTM is the date.
		ref := U32()
		for _, r := range atnRefs {
			ref = append(ref, U32(uint32(r))...)
		}
		ref = append(ref, U32(uint32(ccpText))...)
		var authors []string
		var extra []byte
		for i := range atnRefs {
			atrd := make([]byte, 30)
			if i < len(d.Comments) {
				authors = append(authors, d.Comments[i].Author)
				le.PutUint16(atrd[20:], uint16(i))
				extra = append(extra, Cat(U32(d.Comments[i].Date), make([]byte, 14))...)
			}
			ref = append(ref, atrd...)
		}
		put(4, ref)
		var txt []byte
		for _, s := range atnStarts {
			txt = append(txt, U32(uint32(s))...)
		}
		put(5, txt)
		var xsts []byte
		for _, a := range authors {
			w := utf16.Encode([]rune(a))
			xsts = append(xsts, Cat(U16(uint16(len(w))), U16(w...))...)
		}
		xsts = append(xsts, make([]byte, 2*d.MoreAuthors)...)
		put(36, xsts)
		if d.CommentDates {
			put(112, extra)
		}
	}
	// A field table: the place of each field character in its story,
	// then a Fld of two bytes for each, its character and, for 0x13, the
	// field's type.
	plcfld := func(from, to int, types []byte) []byte {
		if types == nil {
			return nil
		}
		var cps, flds []byte
		n := 0
		for i := from; i < to; i++ {
			switch u := units[i]; u {
			case 0x13, 0x14, 0x15:
				cps = append(cps, U32(uint32(i-from))...)
				typ := byte(0)
				if u == 0x13 {
					typ = 0x01
					if n < len(types) {
						typ = types[n]
					}
					n++
				}
				flds = append(flds, byte(u), typ)
			}
		}
		return Cat(cps, U32(uint32(to-from)), flds)
	}
	put(16, plcfld(0, ccpText, d.FieldTypes))
	put(18, plcfld(ccpText, ccpText+ccpFtn, d.FtnFieldTypes))
	put(31, d.Dop)
	anchors := func(index int, list []DocAnchor, end int) {
		if len(list) == 0 {
			return
		}
		var cps, spas []byte
		for _, a := range list {
			cps = append(cps, U32(uint32(a.CP))...)
			spas = append(spas, append(U32(a.Shape), make([]byte, 22)...)...)
		}
		put(index, Cat(cps, U32(uint32(end)), spas))
	}
	anchors(40, d.Anchors, ccpText)
	anchors(41, d.HdrAnchors, ccpHdd)
	put(50, d.Drawing)
	put(56, txbx)
	put(58, hdrTxbx)
	put(12, bteChpx)
	put(13, btePapx)
	put(73, d.Lists)
	put(74, d.ListOverrides)
	if d.GlossaryNames != nil {
		sttb := U16(0xFFFF, uint16(len(d.GlossaryNames)), 4)
		for i, name := range d.GlossaryNames {
			u := utf16.Encode([]rune(name))
			sttb = Cat(sttb, U16(uint16(len(u))), U16(u...), []byte{d.GlossaryKinds[i], 0}, U16(0xFFFF))
		}
		put(9, sttb)
		var cps []uint32
		for _, cp := range d.GlossaryCPs {
			cps = append(cps, uint32(cp))
		}
		put(10, U32(cps...))
	}
	// The piece table: one piece, or those given, after the lists of
	// changes the pieces name.
	pieces := d.Pieces
	if len(pieces) == 0 {
		pieces = []DocPiece{{}}
	}
	var cps, pcds []byte
	for _, pc := range pieces {
		cps = append(cps, U32(uint32(pc.CP))...)
		at := uint32(docTextAt + width*pc.CP)
		if d.Narrow {
			at = at*2 | 0x40000000
		}
		pcds = append(pcds, Cat(U16(0), U32(at), U16(pc.Prm))...)
	}
	plcpcd := Cat(cps, U32(uint32(len(units))), pcds)
	var clx []byte
	for _, prc := range d.Prcs {
		clx = append(append(append(clx, 1), U16(uint16(len(prc)))...), prc...)
	}
	put(33, Cat(clx, []byte{2}, U32(uint32(len(plcpcd))), plcpcd))

	// The file information block.
	fib := Cat(U16(0xA5EC, 0x00C1, 0, 0x0409, 0, 0x0200, 0x00BF, 0), make([]byte, 16), U16(14), make([]byte, 28), U16(22))
	lw := make([]uint32, 22)
	lw[3], lw[4], lw[5], lw[7], lw[9], lw[10] = uint32(ccpText), uint32(ccpFtn), uint32(ccpHdd), uint32(ccpAtn), uint32(ccpTxbx), uint32(ccpHdrTxbx)
	fib = append(fib, U32(lw...)...)
	fib = append(fib, U16(uint16(pairs))...)
	for i := range fc {
		fib = append(fib, U32(fc[i], lcb[i])...)
	}
	if d.GlossaryNames != nil {
		le.PutUint16(fib[10:], le.Uint16(fib[10:])|0x0002) // fGlsy
	}
	copy(word, fib)
	streams := map[string][]byte{"WordDocument": word, "1Table": table}
	if huge != nil {
		streams["Data"] = huge
	}
	return streams
}

// Word6Run is a run of characters of a document of Word 6 or 95: how
// many bytes of the text, and their changes to the properties, in that
// version's coding (a number of one byte, then what it sets).
type Word6Run struct {
	Len  int
	Chpx []byte
}

// Word6Para is a paragraph of a document of Word 6 or 95: how many
// bytes of the text, its changes to the properties of a paragraph, and
// its style (0, Normal, or one of Word6Doc.Styles).
type Word6Para struct {
	Len  int
	Papx []byte
	Istd byte
}

// Word6Style is a paragraph style of a document of Word 6 or 95: which
// built-in style it is (1 to 9 the headings, 0x0FFE one of the user's),
// the style it is based on (0x0FFF for none), and its changes to its
// paragraphs.
type Word6Style struct {
	Sti  uint16
	Base uint16
	Papx []byte
}

// Word6Section is a section of a document of Word 6 or 95: the flags of
// its headers and footers (sprmSGprfIhdt, 0x01 the header of even pages
// to 0x20 the footer of the first page) and whether its first page has
// its own (sprmSFTitlePage).
type Word6Section struct {
	Ihdt  byte
	Title bool
}

// Word6Comment is a comment of a document of Word 6 or 95.
type Word6Comment struct {
	At     int
	Author int
	Text   string
}

// Word6Doc is a document of Word 6 or 95.
type Word6Doc struct {
	Lid       uint16
	Text      string
	Footnotes []string
	// Headers are the stories of the headers and footers, each a
	// paragraph, in the order the sections' flags give them (Sections);
	// a story past those the flags account for is no header or footer
	// known. After them is the mark Word places past them all.
	Headers []string
	// Sections are the document's sections, each with the flags of the
	// headers and footers it has and whether its first page has its own;
	// Facing says the pages face (the document's properties).
	Sections []Word6Section
	Facing   bool
	// Comments are the document's comments: the character of the text
	// that refers to each (a 0x05), its author's number among Authors,
	// and its text, a paragraph.
	Comments []Word6Comment
	Authors  []string
	// Runs are the runs of the text and of the footnotes after it, each
	// footnote with the mark that ends it. Text they do not cover has no
	// changes.
	Runs []Word6Run
	// StyleChpx is what the style of every paragraph says of its
	// characters; nil for a document with no style sheet.
	StyleChpx []byte
	// CharStyleChpx is what a character style, the style 1, says of its
	// characters; it needs StyleChpx.
	CharStyleChpx []byte
	// Styles are paragraph styles after Normal (and after the character
	// style, where there is one): the first is the style 1, or 2.
	Styles []Word6Style
	// Glossary, where not empty, makes the document a template (fDot)
	// that keeps AutoText: the text of its glossary document, whose file
	// information block is at pnNext x 512 and says it holds only
	// AutoText (fGlsy). Of that block only these, its text's place and
	// its length are written.
	Glossary string
	// GlossaryNames, where set, are the names of the glossary's entries:
	// its structures that tell them apart (SttbfGlsy and PlcfGlsy, at
	// 0xA0 and 0xA8 of its block) are written, the text shared among the
	// entries evenly, the last ending before the text's last character.
	GlossaryNames []string
	// Paras are the paragraphs of the text, each with the bytes it
	// covers (its mark among them) and its changes to the properties of
	// a paragraph; text they do not cover has none. Fonts are the names
	// of the document's fonts, by their number.
	Paras []Word6Para
	Fonts []string
	// FontCharsets are the fonts' character sets, by their number (0,
	// the Western one, where not given).
	FontCharsets []byte
	// ChpxPage, where set, stands in place of the page of the
	// characters' properties: bytes that may be no such page.
	ChpxPage []byte
	// Wide writes the text in units of two bytes, with the flag fExtChar
	// set, as files of Word 95 with extended characters hold it: each
	// character of Text (and of the notes, headers and comments) is one
	// unit, its number the unit's ("\ubbf5" is the unit 0xBBF5, the
	// bytes BB F5 of a code page of two bytes to a character; "\u00e9"
	// the byte E9), and the Len of Runs and Paras count units. The text
	// is one piece of a piece table, with the flag fComplex set (saved
	// fast), or with Full, from fcMin on with no piece table (saved in
	// full).
	Wide bool
	Full bool
	// Macros are WordBasic macros the command table declares (at fcCmds,
	// 0x118), each with its code after the text. MacroExtras puts a menu
	// entry and two toolbars (one built in and changed, one of the
	// template's own) in the table before its strings, as Word places
	// them. Cmds, where set, is written as the command table in place of
	// the one Macros make: bytes that may be no such table.
	Macros      []Word6Macro
	MacroExtras bool
	Cmds        []byte
}

// Word6Macro is a WordBasic macro of a template of Word 6 or 95: its
// name (none: the table names it nowhere), its description, the key its
// code is XORed with (0 for none; a macro made execute-only has one),
// and its code.
type Word6Macro struct {
	Name, Desc string
	Key        byte
	Code       []byte
}

// word6Cmds appends the code of the macros to b and returns the command
// table that declares them: the macros, the menus and toolbars where
// extras is set, the string table (each named macro's name, then its
// description, where it has one) and the table of names.
func word6Cmds(b []byte, macros []Word6Macro, extras bool) ([]byte, []byte) {
	le := binary.LittleEndian
	var mcds, strs, names []byte
	nstr, named := 0, 0
	str := func(v string) uint16 {
		strs = Cat(strs, []byte{byte(len(v))}, []byte(v), U16(1))
		nstr++
		return uint16(nstr - 1)
	}
	for i, m := range macros {
		at := len(b)
		b = append(b, m.Code...)
		ibst := uint16(0x1C + 4*i)
		name, desc := uint16(0xFFFF), uint16(0xFFFF)
		if m.Name != "" {
			name = str(m.Name)
			if m.Desc != "" {
				desc = str(m.Desc)
			}
			names = Cat(names, U16(ibst), []byte{byte(len(m.Name))}, []byte(strings.ToUpper(m.Name)), []byte{0})
			named++
		}
		mcd := make([]byte, 24)
		mcd[0], mcd[1] = 0x55, m.Key
		le.PutUint16(mcd[2:], ibst)
		le.PutUint16(mcd[4:], name)
		le.PutUint16(mcd[6:], desc)
		le.PutUint32(mcd[8:], uint32(at))
		le.PutUint32(mcd[12:], uint32(len(m.Code)))
		le.PutUint32(mcd[20:], uint32(at))
		mcds = append(mcds, mcd...)
	}
	t := Cat([]byte{0xFF, 0x01}, U16(uint16(len(macros))), mcds)
	if extras {
		// A menu entry: 12 bytes. Toolbars: the sizes of a head (18), of
		// a button of the template's own toolbar (14) and of a change to
		// a built-in one (20); a built-in toolbar with one change, the
		// template's own with two buttons, and its name.
		t = Cat(t, []byte{0x05}, U16(1), []byte{0x0A, 0, 4, 0, 0, 0, 2, 0, 0x1C, 0, 0xFF, 0xFF})
		t = Cat(t, []byte{0x12, 0, 0, 6}, U16(18, 14, 20, 2),
			U16(8), make([]byte, 16), U16(1), make([]byte, 20),
			U16(0xFFFF), make([]byte, 16), U16(2), make([]byte, 28),
			[]byte{5}, []byte("Tools"))
	}
	t = Cat(t, []byte{0x10}, U16(uint16(2+len(strs))), strs, []byte{0x11}, U16(uint16(named)), names, []byte{0x40})
	return b, t
}

// Word6Stream returns the WordDocument stream of a document of Word 6 or
// 95: a file information block of that version and the text, bytes in
// the code page of the language lid. The text holds its own marks: 0x0D
// ends a paragraph, 0x07 a cell, and a second 0x07 the row; 0x13, 0x14
// and 0x15 are the marks of a field. footnotes are the texts of
// footnotes referred to by the characters 0x02 of the text, in order.
func Word6Stream(lid uint16, text string, footnotes ...string) []byte {
	return Word6Doc{Lid: lid, Text: text, Footnotes: footnotes}.Stream()
}

// Stream returns the WordDocument stream of the document.
func (d Word6Doc) Stream() []byte {
	lid, text, footnotes := d.Lid, d.Text, d.Footnotes
	le := binary.LittleEndian
	// width is the bytes of a character; units the characters of s, and
	// enc its bytes.
	width := 1
	units := func(s string) []uint16 {
		u := make([]uint16, len(s))
		for i := 0; i < len(s); i++ {
			u[i] = uint16(s[i])
		}
		return u
	}
	if d.Wide {
		width = 2
		units = func(s string) []uint16 {
			var u []uint16
			for _, r := range s {
				u = append(u, uint16(r))
			}
			return u
		}
	}
	count := func(s string) int { return len(units(s)) }
	enc := func(s string) []byte {
		if !d.Wide {
			return []byte(s)
		}
		var out []byte
		for _, u := range units(s) {
			out = le.AppendUint16(out, u)
		}
		return out
	}
	const at = 0x400
	b := make([]byte, at)
	le.PutUint16(b, 0xA5DC)
	le.PutUint16(b[2:], 104)
	le.PutUint16(b[6:], lid)
	le.PutUint32(b[0x18:], at)
	le.PutUint32(b[0x34:], uint32(count(text)))
	body := enc(text)
	var refs, starts []uint32
	for i, u := range units(text) {
		if u == 0x02 {
			refs = append(refs, uint32(i))
		}
	}
	notes := 0
	for _, f := range footnotes {
		starts = append(starts, uint32(notes))
		body = append(body, enc(f+"\r")...)
		notes += count(f) + 1
	}
	le.PutUint32(b[0x38:], uint32(notes))
	// The stories of the headers and footers, after the notes, each with
	// its paragraph mark.
	var hdd []uint32
	headers := 0
	for _, h := range d.Headers {
		hdd = append(hdd, uint32(headers))
		body = append(body, enc(h+"\r")...)
		headers += count(h) + 1
	}
	if len(hdd) > 0 {
		// The mark past them all.
		hdd = append(hdd, uint32(headers))
		body = append(body, enc("\r")...)
		headers++
	}
	le.PutUint32(b[0x3C:], uint32(headers))
	// The comments' text, after the headers'.
	var atn []uint32
	comments := 0
	for _, c := range d.Comments {
		atn = append(atn, uint32(comments))
		body = append(body, enc(c.Text+"\r")...)
		comments += count(c.Text) + 1
	}
	le.PutUint32(b[0x44:], uint32(comments))
	b = append(b, body...)
	if len(hdd) > 0 {
		plc := U32(append(hdd, uint32(headers))...)
		le.PutUint32(b[0xB0:], uint32(len(b)))
		le.PutUint32(b[0xB4:], uint32(len(plc)))
		b = append(b, plc...)
	}
	if len(d.Comments) > 0 {
		// The comments' references: a CP each and the end, then a record
		// of 20 bytes each: the initials, a length and nine characters,
		// and the author's number. Then where each one's text begins.
		var cps []uint32
		var atrd []byte
		for _, c := range d.Comments {
			cps = append(cps, uint32(c.At))
			r := make([]byte, 20)
			r[0], r[1] = 1, 'X'
			le.PutUint16(r[10:], uint16(c.Author))
			atrd = append(atrd, r...)
		}
		plc := append(U32(append(cps, uint32(count(text)))...), atrd...)
		le.PutUint32(b[0x78:], uint32(len(b)))
		le.PutUint32(b[0x7C:], uint32(len(plc)))
		b = append(b, plc...)
		txt := U32(append(atn, uint32(comments), uint32(comments+1))...)
		le.PutUint32(b[0x80:], uint32(len(b)))
		le.PutUint32(b[0x84:], uint32(len(txt)))
		b = append(b, txt...)
		var owners []byte
		for _, a := range d.Authors {
			owners = append(append(owners, byte(len(a))), a...)
		}
		le.PutUint32(b[0x178:], uint32(len(b)))
		le.PutUint32(b[0x17C:], uint32(len(owners)))
		b = append(b, owners...)
	}
	if len(d.Sections) > 0 {
		// The sections: a PLC of where each begins, with a descriptor of
		// 12 bytes each that says where its changes are; the changes,
		// a count in two bytes and the changes.
		var cps []uint32
		var sed []byte
		for i, sec := range d.Sections {
			cps = append(cps, uint32(i*count(text)/len(d.Sections)))
			sepx := []byte{153, sec.Ihdt}
			if sec.Title {
				sepx = append(sepx, 143, 1)
			}
			at := len(b)
			b = append(append(b, U16(uint16(len(sepx)))...), sepx...)
			e := make([]byte, 12)
			le.PutUint32(e[2:], uint32(at))
			sed = append(sed, e...)
		}
		plc := append(U32(append(cps, uint32(count(text)))...), sed...)
		le.PutUint32(b[0x88:], uint32(len(b)))
		le.PutUint32(b[0x8C:], uint32(len(plc)))
		b = append(b, plc...)
	}
	if d.Facing || len(d.Sections) > 0 {
		// The document's properties: whether its pages face.
		dop := []byte{0, 0}
		if d.Facing {
			dop[0] = 1
		}
		le.PutUint32(b[0x150:], uint32(len(b)))
		le.PutUint32(b[0x154:], uint32(len(dop)))
		b = append(b, dop...)
	}
	if len(refs) > 0 {
		ref := append(U32(refs...), U32(uint32(count(text)))...)
		for range refs {
			ref = append(ref, U16(1)...)
		}
		le.PutUint32(b[0x68:], uint32(len(b)))
		le.PutUint32(b[0x6C:], uint32(len(ref)))
		b = append(b, ref...)
		txt := append(U32(starts...), U32(uint32(notes), uint32(notes+1))...)
		le.PutUint32(b[0x70:], uint32(len(b)))
		le.PutUint32(b[0x74:], uint32(len(txt)))
		b = append(b, txt...)
	}
	page := func() int {
		for len(b)%512 != 0 {
			b = append(b, 0)
		}
		return len(b) / 512
	}
	bins := func(where int, pn int) {
		bte := append(U32(at, uint32(at+len(body))), U16(uint16(pn))...)
		le.PutUint32(b[where:], uint32(len(b)))
		le.PutUint32(b[where+4:], uint32(len(bte)))
		b = append(b, bte...)
	}
	if d.Runs != nil || d.ChpxPage != nil {
		// A page of the characters' properties: where each run ends, then
		// for each where its changes are, in pairs of bytes, and the
		// changes themselves from the end of the page down, each after
		// its length.
		pn := page()
		p := make([]byte, 512)
		runs := d.Runs
		covered := 0
		for _, r := range runs {
			covered += r.Len
		}
		if covered < len(body)/width {
			runs = append(append([]Word6Run(nil), runs...), Word6Run{Len: len(body)/width - covered})
		}
		n, top, fc := len(runs), 510, at
		le.PutUint32(p, uint32(fc))
		for i, r := range runs {
			fc += r.Len * width
			le.PutUint32(p[4*(i+1):], uint32(fc))
			if len(r.Chpx) > 0 {
				top = (top - 1 - len(r.Chpx)) &^ 1
				p[top] = byte(len(r.Chpx))
				copy(p[top+1:], r.Chpx)
				p[4*(n+1)+i] = byte(top / 2)
			}
		}
		p[511] = byte(n)
		if d.ChpxPage != nil {
			p = append(append([]byte(nil), d.ChpxPage...), make([]byte, 512)...)[:512]
		}
		b = append(b, p...)
		bins(0xB8, pn)
	}
	if len(d.Fonts) > 0 {
		// The fonts: each its length less one, six bytes of other
		// things, and its name up to a zero.
		var fonts []byte
		for i, name := range d.Fonts {
			chs := byte(0)
			if i < len(d.FontCharsets) {
				chs = d.FontCharsets[i]
			}
			fonts = append(fonts, Cat([]byte{byte(6 + len(name)), 0, 0, 0, chs, 0}, []byte(name), []byte{0})...)
		}
		fonts = append(U16(uint16(2+len(fonts))), fonts...)
		le.PutUint32(b[0xD0:], uint32(len(b)))
		le.PutUint32(b[0xD4:], uint32(len(fonts)))
		b = append(b, fonts...)
	}
	if d.StyleChpx != nil || d.Paras != nil {
		// A page of paragraph properties: where each paragraph ends, then
		// seven bytes for each, of which the first says where its
		// properties are, in pairs of bytes; the properties, from the end
		// of the page down, are their length in pairs, the style 0 in
		// two bytes, and the changes.
		pn := page()
		p := make([]byte, 512)
		paras := d.Paras
		covered := 0
		for _, q := range paras {
			covered += q.Len
		}
		if covered < len(body)/width {
			paras = append(append([]Word6Para(nil), paras...), Word6Para{Len: len(body)/width - covered})
		}
		n, top, fc := len(paras), 510, at
		le.PutUint32(p, uint32(fc))
		// Paragraphs with the same properties share them, as Word's do.
		written := map[string]int{}
		for i, q := range paras {
			fc += q.Len * width
			le.PutUint32(p[4*(i+1):], uint32(fc))
			papx := append([]byte{q.Istd, 0}, q.Papx...)
			if len(papx)%2 != 0 {
				papx = append(papx, 0)
			}
			if off, ok := written[string(papx)]; ok {
				p[4*(n+1)+7*i] = byte(off / 2)
				continue
			}
			top = (top - 1 - len(papx)) &^ 1
			p[top] = byte(len(papx) / 2)
			copy(p[top+1:], papx)
			p[4*(n+1)+7*i] = byte(top / 2)
			written[string(papx)] = top
		}
		p[511] = byte(n)
		b = append(b, p...)
		bins(0xC0, pn)
	}
	if d.StyleChpx != nil || d.Styles != nil {
		// The style sheet: one paragraph style, "Normal", based on none.
		std := Cat(U16(0, 1|0x0FFF<<4, 2, 0), []byte{6}, []byte("Normal"), []byte{0})
		if len(std)%2 != 0 {
			std = append(std, 0)
		}
		std = append(std, Cat(U16(2, 0), U16(uint16(len(d.StyleChpx))), d.StyleChpx)...)
		stsh := Cat(U16(4, 1, 8), U16(uint16(len(std))), std)
		if d.CharStyleChpx != nil {
			// A character style, "Mark", based on none: one list of
			// changes, its characters'.
			std := Cat(U16(0, 2|0x0FFF<<4, 1, 0), []byte{4}, []byte("Mark"), []byte{0})
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(std, Cat(U16(uint16(len(d.CharStyleChpx))), d.CharStyleChpx)...)
			stsh = Cat(U16(4, 2, 8), stsh[6:], U16(uint16(len(std))), std)
		}
		for i, st := range d.Styles {
			// A paragraph style, "S" and its number: its paragraphs'
			// changes after its own number, at an even place, and its
			// characters', none.
			istd := le.Uint16(stsh[2:])
			name := "S" + strconv.Itoa(i+1)
			std := Cat(U16(st.Sti, 1|st.Base<<4, 2, 0), []byte{byte(len(name))}, []byte(name), []byte{0})
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(std, Cat(U16(uint16(2+len(st.Papx)), istd), st.Papx)...)
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(std, U16(0)...)
			stsh = Cat(U16(4, istd+1, 8), stsh[6:], U16(uint16(len(std))), std)
		}
		le.PutUint32(b[0x60:], uint32(len(b)))
		le.PutUint32(b[0x64:], uint32(len(stsh)))
		b = append(b, stsh...)
	}
	if d.Wide && d.Full {
		le.PutUint16(b[10:], le.Uint16(b[10:])|0x1000) // fExtChar
	} else if d.Wide {
		// fComplex and fExtChar; the piece table: one piece, all the
		// characters, at the text, its fc without the bit 0x40000000 that
		// would say it is of bytes.
		le.PutUint16(b[10:], le.Uint16(b[10:])|0x0004|0x1000)
		plc := Cat(U32(0, uint32(len(body)/2)), U16(0), U32(at), U16(0))
		clx := Cat([]byte{2}, U32(uint32(len(plc))), plc)
		le.PutUint32(b[0x160:], uint32(len(b)))
		le.PutUint32(b[0x164:], uint32(len(clx)))
		b = append(b, clx...)
	}
	if d.Macros != nil || d.Cmds != nil {
		t := d.Cmds
		if t == nil {
			b, t = word6Cmds(b, d.Macros, d.MacroExtras)
		}
		le.PutUint32(b[0x118:], uint32(len(b)))
		le.PutUint32(b[0x11C:], uint32(len(t)))
		b = append(b, t...)
	}
	if d.Glossary != "" {
		// A template (fDot) whose glossary document begins at the next
		// page: a file information block that says it holds only
		// AutoText (fGlsy), with its text after it.
		pn := page()
		le.PutUint16(b[8:], uint16(pn))
		le.PutUint16(b[10:], le.Uint16(b[10:])|0x0001)
		g := make([]byte, at)
		le.PutUint16(g, 0xA5DC)
		le.PutUint16(g[2:], 104)
		le.PutUint16(g[6:], lid)
		le.PutUint16(g[10:], 0x0002)
		le.PutUint32(g[0x18:], uint32(len(b)+at))
		le.PutUint32(g[0x34:], uint32(len(d.Glossary)))
		b = append(append(b, g...), d.Glossary...)
		if d.GlossaryNames != nil {
			start := len(b) - len(g) - len(d.Glossary)
			var names []byte
			for _, n := range d.GlossaryNames {
				names = Cat(names, []byte{byte(len(n))}, []byte(n), []byte{0})
			}
			names = Cat(U16(uint16(2+len(names))), names)
			var cps []uint32
			last := len(d.Glossary) - 1
			for i := range d.GlossaryNames {
				cps = append(cps, uint32(i*last/len(d.GlossaryNames)))
			}
			plc := U32(append(cps, uint32(last), uint32(len(d.Glossary)))...)
			le.PutUint32(b[start+0xA0:], uint32(len(b)))
			le.PutUint32(b[start+0xA4:], uint32(len(names)))
			b = append(b, names...)
			le.PutUint32(b[start+0xA8:], uint32(len(b)))
			le.PutUint32(b[start+0xAC:], uint32(len(plc)))
			b = append(b, plc...)
		}
	}
	return b
}

// Template turns the streams of a glossary document (DocFile.Glossary)
// into those of a template that keeps it: the glossary's file
// information block moves to 1024 (pnNext 2), and a template's takes
// its place, with the same table stream, no text of its own, and no
// glossary structures.
func Template(streams map[string][]byte) map[string][]byte {
	le := binary.LittleEndian
	word := append([]byte(nil), streams["WordDocument"]...)
	const at = 1024
	copy(word[at:docTextAt], word[:at])
	main := word[:at]
	le.PutUint16(main[8:], at/512)                               // pnNext
	le.PutUint16(main[10:], le.Uint16(main[10:])&^0x0002|0x0001) // fDot, not fGlsy
	le.PutUint32(main[76:], 0)                                   // ccpText
	for _, i := range []int{9, 10} {
		le.PutUint32(main[154+8*i+4:], 0)
	}
	out := map[string][]byte{}
	for k, v := range streams {
		out[k] = v
	}
	out["WordDocument"] = word
	return out
}
