package gofastmsbin_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/vba/vbatest"
	gofastmsbin "github.com/go-fast-docs/go-fast-msbin"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// The persist numbers and the numbers of the objects of a test
// presentation.
const (
	pptDoc    = 1
	pptMaster = 2
	masterID  = 0x80000000
)

// pptDeck is a presentation for a test: what its document holds besides
// its lists, its master's records, and its slides.
type pptDeck struct {
	doc     [][]byte          // records of the document, after its atom
	master  [][]byte          // records of the master: styles and its drawing
	slides  []pptSlide        // in order
	objects map[uint32][]byte // other objects, by persist number
	omit    bool              // title slides show no date, footer or number
	// notesMaster is the drawing of the notes master, or nil for none;
	// handout, of the handout master.
	notesMaster []byte
	handout     []byte
}

// pptNotesMaster is the persist number of a test presentation's notes
// master.
const pptNotesMaster = 3

// pptHandout is the persist number of a test presentation's handout
// master.
const pptHandout = 4

// pptSlide is a slide of a test presentation.
type pptSlide struct {
	outline []byte   // the texts the outline keeps for it
	records [][]byte // the slide's records after its atom
	shapes  [][]byte
	layout  uint32 // 0 for a title slide
	notes   []byte // the drawing of its notes page, or nil
	alone   bool   // it does not show its master's shapes
}

// file writes the presentation.
func (d pptDeck) file() *t.PPTFile {
	var f t.PPTFile
	f.Edit(pptDoc, d.all())
	return &f
}

// all gives the objects of the presentation by their persist numbers:
// the document, the master, and for the slide with index i the slide
// under 10+2i and its notes page after it.
func (d pptDeck) all() map[uint32][]byte {
	objects := map[uint32][]byte{}
	for id, o := range d.objects {
		objects[id] = o
	}
	var slides, notes [][]byte
	for i, s := range d.slides {
		persist, id := uint32(10+2*i), uint32(256+i)
		slides = append(slides, t.PPTSlidePersist(persist, id), s.outline)
		notesID := uint32(0)
		if s.notes != nil {
			notesID = 512 + uint32(i)
			notes = append(notes, t.PPTSlidePersist(persist+1, notesID))
			objects[persist+1] = t.PPTContainer(t.PPTNotes, 0, t.PPTAtom(0x03F1, 0, t.U32(id, 0)...), s.notes)
		}
		layout := s.layout
		if i > 0 && layout == 0 {
			layout = 1
		}
		if i == 0 && s.layout != 0 {
			layout = s.layout
		}
		objects[persist] = t.PPTContainer(t.PPTSlide, 0, append([][]byte{t.PPTSlideAtom(layout, masterID, notesID, !s.alone)}, append(s.records, t.PPTShapes(s.shapes...))...)...)
	}
	atom := t.PPTDocumentAtom(5760, 4320, 1, d.omit)
	if d.notesMaster != nil {
		// The document names its notes master (notesMasterPersistIdRef).
		objects[pptNotesMaster] = t.PPTContainer(t.PPTNotes, 0, t.PPTAtom(0x03F1, 0, t.U32(0, 0)...), d.notesMaster)
		atom = append([]byte(nil), atom...)
		copy(atom[8+24:], t.U32(pptNotesMaster))
	}
	if d.handout != nil {
		// The document names its handout master (handoutMasterPersistIdRef).
		objects[pptHandout] = t.PPTContainer(0x0FC9, 0, d.handout)
		atom = append([]byte(nil), atom...)
		copy(atom[8+28:], t.U32(pptHandout))
	}
	doc := [][]byte{atom}
	doc = append(doc, d.doc...)
	doc = append(doc, t.PPTContainer(t.PPTSlideList, 1, t.PPTSlidePersist(pptMaster, masterID)))
	doc = append(doc, t.PPTContainer(t.PPTSlideList, 0, slides...))
	if notes != nil {
		doc = append(doc, t.PPTContainer(t.PPTSlideList, 2, notes...))
	}
	objects[pptDoc] = t.PPTContainer(t.PPTDocument, 0, doc...)
	master := d.master
	if master == nil {
		master = [][]byte{t.PPTShapes()}
	}
	objects[pptMaster] = t.PPTContainer(t.PPTMainMaster, 0, append([][]byte{t.PPTSlideAtom(1, 0, 0, false)}, master...)...)
	return objects
}

func (d pptDeck) bytes() []byte { return cfbtest.Compound(d.file().Streams()) }

// slideLines gives the blocks of a slide in a line each: kind, level and
// marker, what is declared of its display, and its text.
func slideLines(part *gofastcore.Part) []string {
	var out []string
	for _, b := range part.Blocks {
		line := fmt.Sprint(b.Kind)
		if b.Level > 0 {
			line += fmt.Sprint(b.Level)
		}
		if b.Marker != "" {
			line += "[" + b.Marker + "]"
		}
		if b.Display != 0 {
			line += " " + b.Display.String()
		}
		switch {
		case b.Table != nil:
			var rows []string
			for _, r := range b.Table.Rows {
				rows = append(rows, strings.Join(r, "|"))
			}
			line += " " + b.Attrs[gofastcore.AttrChart] + " " + strings.Join(rows, "/")
		case b.Image != nil:
			line += fmt.Sprintf(" %s %dx%d %q", b.Image.MIME, b.Image.Width, b.Image.Height, b.Text)
		default:
			line += " " + b.Text
		}
		for _, k := range []string{gofastcore.AttrNoteType, gofastcore.AttrAuthor, gofastcore.AttrDate} {
			if v := b.Attrs[k]; v != "" {
				line += " " + k + "=" + v
			}
		}
		out = append(out, line)
	}
	return out
}

func wantLines(tt *testing.T, what string, got, want []string) {
	tt.Helper()
	if !reflect.DeepEqual(got, want) {
		tt.Errorf("%s:\n got  %q\n want %q", what, got, want)
	}
}

// A slide's title and body are texts of the outline; its text boxes hold
// their own. The body's paragraphs are list items with the bullets the
// master gives their level, unless they say otherwise.
func TestSlideText(tt *testing.T) {
	body := "First point\rA detail\rAnother\rNo bullet here\rOwn bullet"
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"), t.PPTFont(1, "Wingdings")))},
		master: [][]byte{
			// The body: a square from Wingdings at the first level, a dash
			// at the second.
			t.PPTMasterStyle(1, t.PPTParaRun{Bullet: 1, Char: 'n', Font: 1}, t.PPTParaRun{Bullet: 1, Char: '\u2013', Font: 0}),
			t.PPTShapes(),
		},
		slides: []pptSlide{{
			outline: t.Cat(
				t.PPTText(0, "The title\x0bon two lines"),
				t.PPTText(1, body, t.PPTStyle([]t.PPTParaRun{
					{Count: 12, Font: -1}, {Count: 9, Level: 1, Font: -1}, {Count: 8, Font: -1},
					{Count: 15, Bullet: -1, Font: -1}, {Count: 11, Bullet: 1, Char: '*', Font: 0},
				}, nil)),
			),
			shapes: [][]byte{
				t.PPTShape{Top: 1000, Left: 400, Right: 5000, Bottom: 3000, Placeholder: 14, OutlineRef: 2}.Bytes(),
				t.PPTShape{Top: 3200, Left: 400, Right: 2000, Bottom: 3600, Text: t.PPTTextBytes(4, "A box\rof two paragraphs")}.Bytes(),
				t.PPTShape{Top: 200, Left: 400, Right: 5000, Bottom: 800, Placeholder: 13, OutlineRef: 1}.Bytes(),
			},
			layout: 1,
		}, {
			// A title slide: a centred title and a subtitle.
			outline: t.Cat(t.PPTText(6, "Second"), t.PPTText(5, "A subtitle")),
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 15, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Placeholder: 16, OutlineRef: 2}.Bytes(),
			},
		}},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if doc.Source.Format != "ppt" || len(doc.Parts) != 2 {
		tt.Fatalf("%s, %d parts", doc.Source.Format, len(doc.Parts))
	}
	p := &doc.Parts[0]
	if p.Kind != gofastcore.PartSlide || p.Number != 1 || p.Name != "The title on two lines" || p.Width != 720 || p.Height != 540 {
		tt.Errorf("part: %s %d %q %vx%v", p.Kind, p.Number, p.Name, p.Width, p.Height)
	}
	wantLines(tt, "slide 1", slideLines(p), []string{
		"heading1 The title\non two lines",
		"list_item1[\u25fc] First point",
		"list_item2[\u2013] A detail",
		"list_item1[\u25fc] Another",
		"paragraph No bullet here",
		"list_item1[*] Own bullet",
		"paragraph A box",
		"paragraph of two paragraphs",
	})
	if got := p.Blocks[1].Loc.BBox; got != (gofastcore.Rect{X0: 50, Y0: 125, X1: 625, Y1: 375}) {
		tt.Errorf("the body's place: %+v", got)
	}
	wantLines(tt, "slide 2", slideLines(&doc.Parts[1]), []string{"heading1 Second", "heading2 A subtitle"})
}

// Notes are the texts of the slide's notes page; a slide and a shape may
// be hidden; a comment has its author and its date.
func TestNotesHiddenAndComments(tt *testing.T) {
	deck := pptDeck{slides: []pptSlide{{
		outline: t.PPTText(0, "Shown"),
		shapes: [][]byte{
			t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
			t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, "Not shown"),
				Props: []t.ArtProp{{ID: 0x03BF, Value: 0x00020002}}}.Bytes(),
		},
		records: [][]byte{t.PPTCommentOn("Ada", "Check this figure", 2004, 3, 9, 14, 30)},
		notes: t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 11}.Bytes(),
			t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Say this first.\rThen this.")}.Bytes(),
		),
		layout: 1,
	}, {
		outline: t.PPTText(0, "Skipped in the show"),
		shapes:  [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
		records: [][]byte{t.PPTHidden()},
	}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	wantLines(tt, "slide 1", slideLines(&doc.Parts[0]), []string{
		"heading1 Shown",
		"paragraph hidden Not shown",
		"note Say this first. type=speaker",
		"note Then this. type=speaker",
		"note Check this figure type=comment author=Ada date=2004-03-09T14:30:00",
	})
	if doc.Parts[0].Display != 0 || doc.Parts[1].Display != gofastcore.DisplayHidden {
		tt.Errorf("display: %v, %v", doc.Parts[0].Display, doc.Parts[1].Display)
	}
}

// Speaker notes are text with its formatting, in a .ppt file as
// go-fast-ooxml reads them in a .pptx one: the text of every shape of a
// notes page is a speaker's note and a table is a table, in the order the
// shapes of a slide are read in; the page's header and footer follow, as
// a header and a footer. The date and the page's number, which Office
// works out when it prints, are not given; a page-number field in text
// shows the slide's number. The notes master gives every notes page its
// header and footer, where the page has none of its own, and its own
// text; a header or footer the presentation does not show is declared
// hidden. Pictures, charts, videos and other embedded objects are counted,
// not read, the notes master's too (its picture); a chart or an equation
// only a notes page shows is an embedded file.
func TestSpeakerNotes(tt *testing.T) {
	eq := t.MTEF3(t.EqLine(t.EqString(t.EqVariable, "E"), t.EqString(t.EqSymbol, "="), t.EqString(t.EqVariable, "mc"),
		t.EqTmpl(15, 0, t.EqNull(), t.EqLine(t.EqString(t.EqNumber, "2")))))
	equation := t.PPTStorage(cfbtest.Compound(map[string][]byte{"Equation Native": t.EquationNative(eq), "\x01CompObj": make([]byte, 40)}), false)
	picture := []t.ArtProp{{ID: 0x0104, Value: 1}}
	field := func(ph byte, top int16, text string, typ uint16, at uint32) []byte {
		return t.PPTShape{Top: top, Left: 100, Right: 2000, Bottom: top + 200, Placeholder: ph, Text: t.PPTText(4, text, t.PPTField(typ, at))}.Bytes()
	}
	const (
		header = 0x0FF9
		footer = 0x0FFA
		date   = 0x0FF8
		number = 0x0FD8
	)
	cell := func(x, y int32, text string) t.PPTShape {
		return t.PPTShape{Child: &[4]int32{x, y, x + 100, y + 50}, Text: t.PPTText(4, text)}
	}
	deck := pptDeck{
		doc: [][]byte{
			// The notes pages show their header, not their footer.
			t.PPTContainer(t.PPTHeadFoot, 4, t.PPTHeadFootAtom(0x10|0x01|0x08), t.PPTCString(0, "1 May 2004"), t.PPTCString(1, "Course 101"), t.PPTCString(2, "Draft")),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 6, 41), t.PPTExObj(2, 6, 43), t.PPTExObj(3, 4, 44),
				// A video, which shapes name by the number 5.
				t.PPTContainer(0x1006, 0, t.PPTContainer(0x1005, 0, t.PPTAtom(0x1004, 0, t.U32(5, 0)...)))),
		},
		objects: map[uint32][]byte{41: equation, 43: equation, 44: equation},
		notesMaster: t.PPTShapes(
			field(10, 0, "*", header, 0),
			field(9, 4000, "*", footer, 0),
			field(7, 4000, "*", date, 0),
			field(8, 4000, "*", number, 0),
			t.PPTShape{Top: 1000, Left: 100, Right: 5000, Bottom: 3000, Placeholder: 6, Text: t.PPTText(2, "Click to edit the notes")}.Bytes(),
			t.PPTShape{Top: 100, Left: 3000, Right: 5000, Bottom: 300, Text: t.PPTText(4, "Company")}.Bytes(),
			field(0, 4100, "Page *", number, 5),
			t.PPTShape{Top: 100, Left: 5000, Right: 5600, Bottom: 400, Props: picture}.Bytes(),
		),
		slides: []pptSlide{{
			outline: t.PPTText(0, "One"),
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 800, Left: 800, Right: 4000, Bottom: 1600, Data: t.PPTExObjRef(2), Props: picture}.Bytes(),
			},
			notes: t.PPTShapes(
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 11}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Say this.\rThen that.")}.Bytes(),
				t.PPTShape{Top: 1000, Left: 100, Right: 900, Bottom: 1100, Text: t.PPTText(4, "An aside")}.Bytes(),
				t.PPTGroup(
					t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 1200, Left: 800, Right: 2400, Bottom: 1600,
						Props: []t.ArtProp{{ID: 0x039F, Value: 1}, {ID: 0x0380, Text: "Table 1"}}},
					cell(0, 0, "a"), cell(100, 0, "b"),
				),
				field(7, 4000, "*", date, 0),
				field(8, 4000, "*", number, 0),
				field(0, 3800, "Page *", number, 5),
				field(9, 4000, "*", footer, 0),
				t.PPTShape{Top: 2000, Left: 100, Right: 900, Bottom: 2500, Props: picture}.Bytes(),
				t.PPTShape{Top: 2600, Left: 100, Right: 900, Bottom: 3000, Data: t.PPTExObjRef(1), Props: picture}.Bytes(),
				t.PPTShape{Top: 3100, Left: 100, Right: 900, Bottom: 3500, Data: t.PPTExObjRef(2), Props: picture}.Bytes(),
				t.PPTShape{Top: 3150, Left: 1000, Right: 1900, Bottom: 3500, Data: t.PPTExObjRef(3), Props: picture}.Bytes(),
				t.PPTShape{Top: 3150, Left: 2000, Right: 2900, Bottom: 3500, Data: t.PPTExObjRef(5), Props: picture}.Bytes(),
			),
			layout: 1,
		}, {
			outline: t.PPTText(0, "Two"),
			shapes:  [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
			notes: t.PPTShapes(
				field(10, 0, "*", header, 0),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Second")}.Bytes(),
			),
			layout: 1,
		}, {
			// No notes page: nothing of the notes master.
			outline: t.PPTText(0, "Three"),
			shapes:  [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
			layout:  1,
		}},
	}
	var handed []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		handed = append(handed, name)
		return nil, gofastcore.ErrUnsupported
	}}
	doc := mustExtract(tt, deck.bytes(), opts)
	wantLines(tt, "a notes page", slideLines(&doc.Parts[0]), []string{
		"heading1 One",
		"formula E=mc^2",
		"note Say this. type=speaker",
		"note Then that. type=speaker",
		"note An aside type=speaker",
		"table  a|b",
		"note Page 1 type=speaker",
		"footer Draft",
		"header Course 101",
		"header Company",
		"footer Page 1",
	})
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindTable && b.Attrs[gofastcore.AttrName] != "Table 1" {
			tt.Errorf("the table's name: %+v", b.Attrs)
		}
		if b.Kind != gofastcore.KindHeading && b.Kind != gofastcore.KindFormula && b.Loc.BBox != (gofastcore.Rect{}) {
			tt.Errorf("a block of a printed page has a place on the slide: %+v", b)
		}
	}
	wantLines(tt, "a notes page with a header of its own", slideLines(&doc.Parts[1]), []string{
		"heading1 Two",
		"note Second type=speaker",
		"header Course 101",
		"footer hidden Draft",
		"header Company",
		"footer Page 2",
	})
	wantLines(tt, "no notes page", slideLines(&doc.Parts[2]), []string{"heading1 Three"})
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "2 objects in speaker notes, 2 pictures in speaker notes, 1 audio or video clip in speaker notes, 1 chart in speaker notes" {
		tt.Errorf("unread content: %+v", doc.Warnings)
	}
	// The equation the slide shows is read there; the equation and the
	// chart only the notes page shows are embedded files.
	if len(doc.Children) != 2 || strings.Join(handed, " ") != "object41 object44" {
		tt.Errorf("embedded files: %d, handed on %v", len(doc.Children), handed)
	}
	// Listed and not handed on, the same.
	listed := mustExtract(tt, deck.bytes(), nil)
	if len(listed.Children) != 2 || listed.Children[0].Source.Name != "object41" || listed.Children[1].Source.Name != "object44" {
		tt.Errorf("embedded files listed: %d", len(listed.Children))
	}
}

// A character of a symbol font is the character a reader sees; a field
// is what the slide puts in it; a link is a span of the text.
func TestSymbolsFieldsAndLinks(tt *testing.T) {
	text := "Go \uf0e0 there, slide * of the deck"
	deck := pptDeck{
		doc: [][]byte{
			t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"), t.PPTFont(1, "Wingdings"))),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, "https://example.com/there")),
		},
		slides: []pptSlide{{}, {
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, text,
				t.PPTStyle([]t.PPTParaRun{{Count: len([]rune(text)) + 1, Font: -1}},
					[]t.PPTCharRun{{Count: 3, Font: 0, Sym: -1}, {Count: 1, Font: 1, Sym: -1}, {Count: len([]rune(text)) - 3, Font: 0, Sym: -1}}),
				t.PPTField(0x0FD8, 18),
				t.PPTLink(7, 4, 5, 10),
				t.PPTLink(0, 2, 0, 2))}.Bytes()},
		}},
	}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Spans: true})
	b := doc.Parts[1].Blocks[0]
	if b.Text != "Go \U0001f86a there, slide 2 of the deck" {
		tt.Errorf("text: %q", b.Text)
	}
	if len(b.Spans) != 1 || b.Spans[0].Href != "https://example.com/there" || b.Text[b.Spans[0].Start:b.Spans[0].End] != "there" {
		tt.Errorf("spans: %+v", b.Spans)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || !strings.HasPrefix(w.Message, "1 action") {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
}

// An action that opens a file (Hyperlink to: Other File, the .pptx
// ppaction://hlinkfile; Other PowerPoint Presentation, hlinkpres) is
// active content, on a range of text or on a shape, as one that starts a
// program is; on text, its address is still the link's, and the file it
// opens is read as text (TestActionTargets). A link to an address is not
// counted.
func TestOpenFileAction(tt *testing.T) {
	text := "See the report or the site or the deck"
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(1, "report.doc"), t.PPTHyperlink(2, "https://example.com/"),
			t.PPTHyperlink(3, "other.ppt"))},
		slides: []pptSlide{{
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, text,
					t.PPTLinkTo(1, 4, 0x0A, 8, 14), t.PPTLinkTo(2, 4, 0x08, 22, 26), t.PPTLinkTo(3, 4, 0x09, 34, 38))}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, "A button"), Data: t.PPTClick(1, 4, 0x0A)}.Bytes(),
				t.PPTShape{Top: 700, Left: 100, Right: 900, Bottom: 900, Text: t.PPTText(4, "Another"), Data: t.PPTClick(3, 4, 0x09)}.Bytes(),
			},
			layout: 1,
		}},
	}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks[0]
	if len(b.Spans) != 3 || b.Spans[0].Href != "report.doc" || b.Text[b.Spans[0].Start:b.Spans[0].End] != "report" || b.Spans[1].Href != "https://example.com/" ||
		b.Spans[2].Href != "other.ppt" || b.Text[b.Spans[2].Start:b.Spans[2].End] != "deck" {
		tt.Errorf("spans: %+v", b.Spans)
	}
	w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent)
	if !ok || w.Message != "4 actions that start a program, open a file or run a macro (read as text into the stored part); none of it is run" || w.Severity != gofastcore.SeverityInfo {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); ok {
		tt.Errorf("a link counted as an external reference: %+v", doc.Warnings)
	}
}

// What an action that is active content would run is given as text, as
// go-fast-pdf gives what a Launch action would start: a code block stored
// as a macro, without a language, after what the slide shows, with the
// place of the action's record in the stream: a block for each action's
// record, however many run the same, so that each traces to its source,
// and one for a link written in several runs, whose place runs from the
// first run's action to the last's. A macro's
// or a program's name is its MacroNameAtom, an object's verb its number,
// a file the address of the link. An action whose target is not text (no
// MacroNameAtom, a link to a file the presentation does not keep) is
// active content of its own kind, and counted in input.unread_content.
// A link to an address is not counted.
func TestActionTargets(tt *testing.T) {
	text := "Open the report or run the macro or the other"
	macro := func(name string, named bool, from, to uint32) []byte {
		return t.Cat(t.PPTRun(1, 0, name, named), t.PPTAtom(0x0FDF, 0, t.U32(from, to)...))
	}
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(1, "report.doc"), t.PPTHyperlink(2, "https://example.com/"))},
		slides: []pptSlide{{
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, text,
					t.PPTLinkTo(1, 4, 0x0A, 9, 15), macro("Module1.Report", true, 27, 32), macro("", false, 40, 45))}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, "Run the tool"), Data: t.PPTRun(2, 0, `C:\tools\tool.exe`, true)}.Bytes(),
				t.PPTShape{Top: 700, Left: 100, Right: 900, Bottom: 900, Text: t.PPTText(4, "Play it"), Data: t.PPTRun(5, 1, "", false)}.Bytes(),
				t.PPTShape{Top: 1000, Left: 100, Right: 900, Bottom: 1200, Text: t.PPTText(4, "The site"), Data: t.PPTClick(2, 4, 0x08)}.Bytes(),
				t.PPTShape{Top: 1300, Left: 100, Right: 900, Bottom: 1500, Text: t.PPTText(4, "No name"), Data: t.PPTRun(2, 0, "", false)}.Bytes(),
				t.PPTShape{Top: 1600, Left: 100, Right: 900, Bottom: 1800, Text: t.PPTText(4, "Lost file"), Data: t.PPTClick(9, 4, 0x0A)}.Bytes(),
				t.PPTShape{Top: 1900, Left: 100, Right: 900, Bottom: 2100, Text: t.PPTText(4, "Again"), Data: t.PPTRun(2, 0, `C:\tools\tool.exe`, true)}.Bytes(),
				t.PPTShape{Top: 2200, Left: 100, Right: 900, Bottom: 2400, Text: t.PPTText(4, "Two runs",
					t.PPTLinkTo(1, 4, 0x0A, 0, 3), t.PPTLinkTo(1, 4, 0x0A, 3, 8))}.Bytes(),
			},
			layout: 1,
		}},
	}
	f := deck.file()
	stream := f.Streams()["PowerPoint Document"]
	doc := mustExtract(tt, cfbtest.Compound(f.Streams()), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != "6 actions that start a program, open a file or run a macro (read as text into the stored part), "+
		"3 actions that start a program, open a file or run a macro named by other than text; none of it is run" {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
	if !ok || w.Severity != gofastcore.SeverityWarning || w.Message != "3 actions whose targets are not text" {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	var given []string
	var lengths []int64 // how far each place runs past its first record
	places := map[int64]bool{}
	shown := 0
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrStored] == "" {
			if len(given) > 0 {
				tt.Errorf("%q after what the actions would run", b.Text)
			}
			shown++
			continue
		}
		given = append(given, b.Text)
		if b.Kind != gofastcore.KindCode || b.Language != "" || b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro {
			tt.Errorf("%q: %+v", b.Text, b)
		}
		// The place of the action's record: an InteractiveInfo container
		// in the stream, each block's its own.
		l := b.Loc
		if l.Path != "PowerPoint Document" || l.Length < 8 || l.Offset+l.Length > int64(len(stream)) ||
			binary.LittleEndian.Uint16(stream[l.Offset+2:]) != t.PPTInteractive || places[l.Offset] {
			tt.Errorf("%q: place %+v", b.Text, l)
			continue
		}
		places[l.Offset] = true
		lengths = append(lengths, l.Length-8-int64(binary.LittleEndian.Uint32(stream[l.Offset+4:])))
	}
	want := []string{"Action open file: report.doc", "Action run macro: Module1.Report", `Action start program: C:\tools\tool.exe`, "Action OLE verb: 1",
		`Action start program: C:\tools\tool.exe`, "Action open file: report.doc"}
	if shown != 8 || !slices.Equal(given, want) {
		tt.Errorf("%d shown, given %q, want %q", shown, given, want)
	}
	// Each place is one record, but for the link in two runs: from its
	// first action through the range of the first run (8 bytes and 8 of
	// header) to the end of the second action, as long again.
	if len(lengths) == len(want) {
		first := int64(len(t.PPTClick(1, 4, 0x0A)))
		if !slices.Equal(lengths[:5], []int64{0, 0, 0, 0, 0}) || lengths[5] != first+16 {
			tt.Errorf("places beyond their records: %d (an action %d bytes)", lengths, first)
		}
	}
	// They are stored: Markdown leaves them out unless asked.
	if md := doc.Markdown(); strings.Contains(md, "Action") {
		tt.Errorf("markdown:\n%s", md)
	}
	if err := doc.Validate(); err != nil {
		tt.Error(err)
	}
}

// What an action of a master's shape would run is given on every slide
// that shows the shape, after what the slide shows, as the slide's own
// actions are, with the place of its record; it is counted once however
// many slides show it, and the control characters of a name are taken
// out and counted on each slide (A15). That of a master's placeholder,
// which no slide shows, is given in the stored part, which a presentation
// with no macros has for it. On a slide that does not show its master's
// shapes, the shape's text and its action are declared hidden.
func TestMasterActionTargets(tt *testing.T) {
	deck := pptDeck{
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "Help"), Data: t.PPTRun(1, 0, "Show\x01Help", true)}.Bytes(),
			t.PPTShape{Top: 200, Left: 400, Right: 5000, Bottom: 800, Placeholder: 1, Text: t.PPTText(0, "Click to edit the title"), Data: t.PPTRun(1, 0, "OnTitle", true)}.Bytes(),
		)},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1},
			{outline: t.PPTText(0, "Two"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1, alone: true},
		},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if len(doc.Parts) != 3 {
		tt.Fatalf("parts: %+v", doc.Parts)
	}
	wantLines(tt, "slide 1", slideLines(&doc.Parts[0]), []string{"heading1 One", "header Help", "code Action run macro: ShowHelp"})
	wantLines(tt, "slide 2", slideLines(&doc.Parts[1]), []string{"heading1 Two", "header hidden Help", "code hidden Action run macro: ShowHelp"})
	for _, p := range doc.Parts[:2] {
		b := p.Blocks[2]
		if b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || b.Loc.Path != "PowerPoint Document" || b.Loc.Length == 0 || b.Loc.Offset != doc.Parts[0].Blocks[2].Loc.Offset {
			tt.Errorf("slide %d: %+v", p.Number, b)
		}
		if w, ok := warning(p.Warnings, gofastcore.WarnTextControlCharactersRemoved); !ok || w.Message != "1" {
			tt.Errorf("slide %d: %+v", p.Number, p.Warnings)
		}
	}
	last := doc.Parts[2]
	if last.Kind != gofastcore.PartStored || len(last.Blocks) != 1 || last.Blocks[0].Text != "Action run macro: OnTitle" ||
		last.Blocks[0].Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || last.Blocks[0].Loc.Length == 0 {
		tt.Fatalf("stored part: %+v", last)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok ||
		w.Message != "2 actions that start a program, open a file or run a macro (read as text into the stored part); none of it is run" {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
}

// What a master holds of its own is on every slide that follows it, at
// its head or its foot; the date, the footer and the number of the slide
// are shown where the presentation says, in the master's words, read in
// their place among the slide's shapes. On a slide that does not follow
// its master, and where the presentation or the slide says a date,
// footer or number is not shown (on title slides here), each is given
// all the same, declared hidden (A15), the slide's number too.
func TestMasterTextAndFooters(tt *testing.T) {
	group, pictures := t.PPTPictures(t.PNG(4, 3))
	deck := pptDeck{
		doc: [][]byte{
			group,
			t.PPTContainer(t.PPTHeadFoot, 3, t.PPTHeadFootAtom(0x2D), t.PPTCString(0, "March 2004"), t.PPTCString(2, "Confidential")),
		},
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The Company")}.Bytes(),
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The Company")}.Bytes(), // twice in one place
			t.PPTShape{Top: 150, Left: 5000, Right: 5600, Bottom: 450, Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 1000, Bottom: 4200, Placeholder: 7, Text: t.PPTText(4, "*", t.PPTField(0x0FF8, 0))}.Bytes(),
			t.PPTShape{Top: 4000, Left: 2000, Right: 3500, Bottom: 4200, Placeholder: 9, Text: t.PPTText(4, "*", t.PPTField(0x0FFA, 0))}.Bytes(),
			t.PPTShape{Top: 4000, Left: 5000, Right: 5600, Bottom: 4200, Placeholder: 8, Text: t.PPTText(4, "Page *", t.PPTField(0x0FD8, 5))}.Bytes(),
			t.PPTShape{Top: 200, Left: 400, Right: 5000, Bottom: 800, Placeholder: 1, Text: t.PPTText(0, "Click to edit the title")}.Bytes(),
		)},
		omit: true,
		slides: []pptSlide{
			{outline: t.PPTText(6, "Opening"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 15, OutlineRef: 1}.Bytes()}},
			{outline: t.PPTText(0, "Figures"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}},
			{outline: t.PPTText(0, "Alone"), alone: true, shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
				// The slide says for itself what it shows: its number only.
				records: [][]byte{t.PPTContainer(t.PPTHeadFoot, 0, t.PPTHeadFootAtom(0x08))}},
		},
	}
	streams := deck.file().Streams()
	streams["Pictures"] = pictures
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	wantLines(tt, "the title slide", slideLines(&doc.Parts[0]), []string{
		"heading1 Opening", "footer hidden March 2004", "footer hidden Confidential", "footer hidden Page 1", "header The Company", `image image/png 4x3 ""`,
	})
	wantLines(tt, "a slide", slideLines(&doc.Parts[1]), []string{
		"heading1 Figures", "footer March 2004", "footer Confidential", "footer Page 2", "header The Company", `image image/png 4x3 ""`,
	})
	// The slide's own record of what it shows has no date or footer of
	// its own: they come to nothing.
	wantLines(tt, "a slide that does not follow its master", slideLines(&doc.Parts[2]), []string{
		"heading1 Alone", "footer Page 3", "header hidden The Company", `image hidden image/png 4x3 ""`,
	})
	// Each block from the master records the place of its shape's
	// record in the stream as well as its box on the slide.
	data := streams["PowerPoint Document"]
	for _, b := range doc.Parts[1].Blocks[1:] {
		at := b.Loc.Offset
		if b.Loc.Path != "PowerPoint Document" || b.Loc.Length < 8 || at+b.Loc.Length > int64(len(data)) ||
			binary.LittleEndian.Uint16(data[at+2:]) != 0xF004 || int64(binary.LittleEndian.Uint32(data[at+4:]))+8 != b.Loc.Length || b.Loc.BBox == (gofastcore.Rect{}) {
			tt.Errorf("%q: place %+v", b.Text, b.Loc)
		}
	}
	// Without pictures the picture is not given.
	doc = mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{Images: gofastcore.ImagesNone})
	wantLines(tt, "no pictures", slideLines(&doc.Parts[0]), []string{
		"heading1 Opening", "footer hidden March 2004", "footer hidden Confidential", "footer hidden Page 1", "header The Company",
	})
}

// Numbered paragraphs have their numbers, which the extension of
// PowerPoint 2000 keeps: for a text of the outline with the document,
// for a shape's own text with the shape.
func TestNumberedParagraphs(tt *testing.T) {
	body := "One\rTwo\rAside\rThree"
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTList, 0, t.PPTTags("___PPT9",
			t.PPTOutlineNumbers(256, 1, t.PPTAutoNumbers([3]int{1, -1, 0}, [3]int{0, -1, 0}))))},
		slides: []pptSlide{{
			outline: t.PPTText(1, body, t.PPTStyle([]t.PPTParaRun{{Count: 20, Font: -1}},
				[]t.PPTCharRun{{Count: 8, Font: -1, Sym: -1}, {Count: 6, Font: -1, Sym: -1, Ext: 1}, {Count: 6, Font: -1, Sym: -1}})),
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 14, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, "alpha\rbeta"),
					Data: t.PPTTags("___PPT9", t.PPTAutoNumbers([3]int{1, 9, 3}))}.Bytes(),
			},
			layout: 1,
		}},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	wantLines(tt, "numbers", slideLines(&doc.Parts[0]), []string{
		"list_item1[1.] One", "list_item1[2.] Two", "list_item1[\u2022] Aside", "list_item1[1.] Three",
		"list_item1[c)] alpha", "list_item1[d)] beta",
	})
	if !doc.Parts[0].Blocks[0].Ordered || doc.Parts[0].Blocks[2].Ordered {
		tt.Errorf("ordered: %v %v", doc.Parts[0].Blocks[0].Ordered, doc.Parts[0].Blocks[2].Ordered)
	}
}

// A table is a group of shapes that says it is one: its cells are placed
// by where they are. A group's shapes say their places in the group's
// own coordinates.
func TestTablesAndGroups(tt *testing.T) {
	cell := func(x, y int32, text string) t.PPTShape {
		return t.PPTShape{Child: &[4]int32{x, y, x + 100, y + 50}, Text: t.PPTText(4, text)}
	}
	deck := pptDeck{slides: []pptSlide{{
		shapes: [][]byte{
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 800, Left: 800, Right: 2400, Bottom: 1600,
					Props: []t.ArtProp{{ID: 0x039F, Value: 1}}},
				cell(100, 50, "d"), cell(0, 0, "a"), cell(100, 0, "b"), cell(0, 50, "c"),
			),
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 1000, 1000}, Top: 2400, Left: 800, Right: 3200, Bottom: 4000},
				t.PPTShape{Child: &[4]int32{500, 500, 1000, 1000}, Text: t.PPTText(4, "in a group")},
			),
		},
		layout: 1,
	}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	wantLines(tt, "table", slideLines(&doc.Parts[0]), []string{"table  a|b/c|d", "paragraph in a group"})
	if got := doc.Parts[0].Blocks[1].Loc.BBox; got != (gofastcore.Rect{X0: 250, Y0: 400, X1: 400, Y1: 500}) {
		tt.Errorf("the grouped shape's place: %+v", got)
	}
}

// The presentation is what its last edit left: an object a later edit
// wrote takes the place of the one before it.
func TestLaterEditsWin(tt *testing.T) {
	deck := pptDeck{slides: []pptSlide{{
		shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, "as first saved")}.Bytes()},
		layout: 1,
	}}}
	f := deck.file()
	f.Edit(pptDoc, map[uint32][]byte{10: t.PPTContainer(t.PPTSlide, 0, t.PPTSlideAtom(1, masterID, 0, true),
		t.PPTShapes(t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, "as saved again")}.Bytes()))})
	doc := mustExtract(tt, cfbtest.Compound(f.Streams()), nil)
	wantLines(tt, "after two edits", slideLines(&doc.Parts[0]), []string{"paragraph as saved again"})

	// A file whose Current User stream does not lead to the last edit is
	// read from the last edit its stream holds, and says so.
	streams := f.Streams()
	streams["Current User"] = []byte("someone")
	doc = mustExtract(tt, cfbtest.Compound(streams), nil)
	wantLines(tt, "no current user", slideLines(&doc.Parts[0]), []string{"paragraph as saved again"})
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputRepaired); !ok {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}

	// A presentation saved for PowerPoint 95 and 97 both keeps the one
	// that is read in a storage of its own.
	dual := map[string][]byte{"PowerPoint Document": {1, 2, 3}, "Text_Content": {1}, "PersistentStorage Directory": {1}}
	for name, data := range f.Streams() {
		dual["PP97_DUALSTORAGE/"+name] = data
	}
	doc = mustExtract(tt, cfbtest.Compound(dual), nil)
	wantLines(tt, "dual storage", slideLines(&doc.Parts[0]), []string{"paragraph as saved again"})
}

// What a presentation holds that is not read is said, with how many:
// the sounds it keeps, and the videos and the sounds it plays from
// outside.
func TestPresentationUnreadContent(tt *testing.T) {
	sound := func() []byte { return t.PPTContainer(0x07E6, 0, t.PPTAtom(0x07E7, 0, make([]byte, 8)...)) }
	deck := pptDeck{
		doc: [][]byte{
			t.PPTContainer(0x07E4, 5, t.PPTAtom(0x07E5, 0, t.U32(2)...), sound(), sound()),
			t.PPTContainer(t.PPTExObjList, 0,
				t.PPTContainer(0x1006, 0, t.PPTContainer(0x1005, 0, t.PPTAtom(0x1004, 0, make([]byte, 8)...))),
				t.PPTContainer(0x1010, 0, t.PPTAtom(0x1004, 0, make([]byte, 8)...))),
		},
		slides: []pptSlide{{outline: t.PPTText(0, "A slide"), layout: 1,
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}}},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "4 audio or video clips" || w.Severity != gofastcore.SeverityWarning {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	// A presentation with none says nothing of them.
	deck.doc = nil
	if _, ok := warning(mustExtract(tt, deck.bytes(), nil).Warnings, gofastcore.WarnInputUnreadContent); ok {
		tt.Error("a presentation with no sound or video says it has some")
	}
}

// A title of very many paragraphs is one heading, and joining them costs
// no more than their text: not a copy of the heading for every paragraph.
func TestPresentationLongTitle(tt *testing.T) {
	const n = 60000
	lines := make([]string, n)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i) + " of a title, some forty bytes long"
	}
	deck := pptDeck{slides: []pptSlide{{
		outline: t.PPTText(0, strings.Join(lines, "\r")),
		shapes:  [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
		layout:  1,
	}}}
	data := deck.bytes()
	start := time.Now()
	doc := mustExtract(tt, data, nil)
	took := time.Since(start)
	b := doc.Parts[0].Blocks
	if len(b) != 1 || b[0].Kind != gofastcore.KindHeading || b[0].Text != strings.Join(lines, "\n") {
		tt.Fatalf("%d blocks; the first has %d bytes", len(b), len(b[0].Text))
	}
	limit := 2 * time.Second
	if underRace {
		limit = time.Minute
	}
	if took > limit {
		tt.Errorf("a title of %d paragraphs took %v", n, took)
	}
}

// An equation of the Equation Editor is read with the slide that shows
// it, in the linear form, where its picture stands; it is no embedded
// file then. One that cannot be read stays a picture and a file.
func TestPresentationEquations(tt *testing.T) {
	eq := t.MTEF3(t.EqLine(t.EqString(t.EqVariable, "E"), t.EqString(t.EqSymbol, "="), t.EqString(t.EqVariable, "mc"),
		t.EqTmpl(15, 0, t.EqNull(), t.EqLine(t.EqString(t.EqNumber, "2")))))
	strange := t.MTEF3(t.EqLine(t.EqString(t.EqVariable, "a"), t.EqChar(t.EqSymbol, 0xE123)))
	object := func(mtef []byte) []byte {
		return cfbtest.Compound(map[string][]byte{"Equation Native": t.EquationNative(mtef), "\x01CompObj": make([]byte, 40)})
	}
	group, _ := t.PPTPictures(t.PNG(4, 3))
	picture := []t.ArtProp{{ID: 0x0104, Value: 1}}
	deck := pptDeck{
		doc: [][]byte{
			group,
			t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 6, 40), t.PPTExObj(2, 6, 41), t.PPTExObj(3, 6, 42)),
		},
		objects: map[uint32][]byte{40: t.PPTStorage(object(eq), true), 41: t.PPTStorage(object(eq[:len(eq)-4]), false), 42: t.PPTStorage(object(strange), true)},
		slides: []pptSlide{{
			shapes: [][]byte{
				t.PPTShape{Top: 800, Left: 800, Right: 4000, Bottom: 1600, Data: t.PPTExObjRef(1), Props: picture}.Bytes(),
				t.PPTShape{Top: 2400, Left: 800, Right: 4000, Bottom: 3200, Data: t.PPTExObjRef(2), Props: picture}.Bytes(),
				t.PPTShape{Top: 3300, Left: 800, Right: 4000, Bottom: 4000, Data: t.PPTExObjRef(3), Props: picture}.Bytes(),
			},
			layout: 1,
		}},
	}
	var handed []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		handed = append(handed, name)
		return nil, gofastcore.ErrUnsupported
	}}
	doc := mustExtract(tt, deck.bytes(), opts)
	wantLines(tt, "equations", slideLines(&doc.Parts[0]), []string{"formula E=mc^2", `image  0x0 ""`, "formula a\uFFFD"})
	b := doc.Parts[0].Blocks[0]
	if b.Attrs[gofastcore.AttrNotation] != gofastcore.NotationUnicodeMath || b.Loc.BBox != (gofastcore.Rect{X0: 100, Y0: 100, X1: 500, Y1: 200}) {
		tt.Errorf("the equation: %+v, at %+v", b.Attrs, b.Loc.BBox)
	}
	if len(doc.Children) != 1 || len(handed) != 1 || handed[0] != "object41" {
		tt.Errorf("embedded files: %d, handed on %v", len(doc.Children), handed)
	}
	if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); !ok || !strings.HasPrefix(w.Message, "1 characters of equations") {
		tt.Errorf("warnings: %+v", doc.Parts[0].Warnings)
	}
	// Within a limit on what may be expanded, whatever is left of it:
	// a valid document, the equations over it not read, and said.
	for _, limit := range []int64{1, 100, 1500, 1600, 3000, 3200, 5000} {
		for _, o := range []*gofastcore.Options{{}, {Child: opts.Child}} {
			o.Limits.MaxDecodedBytes = limit
			tight, err := extract(deck.bytes(), o)
			checkOutcome(tt, tight, err)
			if tight == nil {
				continue
			}
			_, onSlide := warning(tight.Parts[0].Warnings, gofastcore.WarnLimitExceeded)
			_, onDoc := warning(tight.Warnings, gofastcore.WarnLimitExceeded)
			if limit < 1500 && !onSlide && !onDoc {
				tt.Errorf("a limit of %d bytes expanded: nothing says it was met", limit)
			}
		}
	}
	// A limit on the text holds for equations as for any text.
	small := mustExtract(tt, deck.bytes(), &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: gofastcore.BlockCost + 3}})
	if n := len(small.Parts[0].Blocks); n != 0 {
		tt.Errorf("%d blocks within a limit below the first equation", n)
	}
	if _, ok := warning(small.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok {
		tt.Errorf("warnings: %+v", small.Parts[0].Warnings)
	}
}

// A Microsoft Graph chart is read with the slide that shows it, from its
// datasheet; other embedded objects are documents of their own; the
// modules of the VBA project are in the stored part.
func TestPresentationObjects(tt *testing.T) {
	label := func(row, col uint16, text string) []byte {
		return t.Rec(0x0004, t.Cat(t.U16(row, col), []byte{0, 0, 0, byte(len(text)), 0}, []byte(text))...)
	}
	number := func(row, col uint16, v float64) []byte {
		return t.Rec(0x0003, t.Cat(t.U16(row, col), []byte{0, 0, 0}, t.F64(v))...)
	}
	graph := t.BookFile(t.Workbook(nil, t.Sheet{Name: "Graph", Kind: 2, Records: [][]byte{
		label(0, 1, "2001"), label(0, 2, "2002"),
		label(1, 0, "East"), number(1, 1, 10), number(1, 2, 12.5),
		label(2, 0, "West"), number(2, 1, 7), number(2, 2, 8),
		t.Rec(0x1002, make([]byte, 16)...), t.Rec(0x1033),
		t.ChartType(0x1017, t.U16(0, 150, 0), false),
		t.Rec(0x1034),
	}}))
	book := cfbtest.Compound(map[string][]byte{"Workbook": t.Cat(t.BOF(0x0005), t.EOF())})
	project := cfbtest.Compound(vbatest.VBAStreams("", 1252, vbatest.VBAModule{Name: "Module1", Code: "Sub Hello()\r\nEnd Sub\r\n"},
		vbatest.VBAModule{Name: "Stomped", Code: ""}))
	deck := pptDeck{
		doc: [][]byte{
			t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 4, 40), t.PPTExObj(2, 3, 41)),
			t.PPTVbaInfo(42),
		},
		objects: map[uint32][]byte{40: t.PPTStorage(graph, true), 41: t.PPTStorage(book, false), 42: t.PPTStorage(project, true)},
		slides: []pptSlide{{
			shapes: [][]byte{
				t.PPTShape{Top: 800, Left: 800, Right: 4000, Bottom: 3200, Data: t.PPTExObjRef(1)}.Bytes(),
				t.PPTShape{Top: 3300, Left: 800, Right: 4000, Bottom: 4000, Data: t.PPTExObjRef(2)}.Bytes(),
			},
			layout: 1,
		}},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		tt.Fatalf("%d parts", len(doc.Parts))
	}
	wantLines(tt, "chart", slideLines(&doc.Parts[0]), []string{"table bar |East|West/2001|10|7/2002|12.5|8"})
	if got := doc.Parts[0].Blocks[0].Loc.BBox; got != (gofastcore.Rect{X0: 100, Y0: 100, X1: 500, Y1: 400}) {
		tt.Errorf("the chart's place: %+v", got)
	}
	if got := doc.Parts[1].Blocks; len(got) == 0 || !strings.Contains(got[len(got)-1].Text, "Sub Hello()") {
		tt.Errorf("the stored part: %+v", got)
	}
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	// A module with no source text: its compiled code is not read.
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Severity != gofastcore.SeverityWarning ||
		w.Message != "1 VBA module with no source text (its compiled code not read)" {
		tt.Errorf("warnings: %+v", doc.Warnings)
	}
	if len(doc.Children) != 1 || doc.Children[0].Source.Name != "object41.xls" || doc.Children[0].Source.MIME != "application/vnd.ms-excel" {
		tt.Fatalf("children: %+v", doc.Children)
	}
}

// What a presentation may hold is bounded, and a slide the limit cuts
// says so; a presentation with nothing in it that can be found has one
// part that says so.
func TestPresentationLimitsAndDamage(tt *testing.T) {
	var slides []pptSlide
	for i := 0; i < 40; i++ {
		slides = append(slides, pptSlide{layout: 1, shapes: [][]byte{
			t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Text: t.PPTText(4, strings.Repeat("words and more words ", 20))}.Bytes()}})
	}
	data := pptDeck{slides: slides}.bytes()
	e := gofastmsbin.Extractor{}
	doc, err := extract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 4000}})
	if err != nil {
		tt.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		tt.Fatal(err)
	}
	cut := false
	for _, p := range doc.Parts {
		if _, ok := warning(p.Warnings, gofastcore.WarnLimitExceeded); ok {
			cut = true
		}
	}
	if !cut {
		tt.Errorf("no slide says the limit was reached: %+v", doc.Warnings)
	}
	size := 0
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			size += len(b.Text)
		}
	}
	if size > 4000 {
		tt.Errorf("%d bytes of text within a limit of 4000", size)
	}
	// A cancelled context ends the reading.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Extract(ctx, bytes.NewReader(data), int64(len(data)), nil); err == nil {
		tt.Error("no error for a cancelled context")
	}
	// The stream cut in the middle of the document: nothing is found.
	streams := pptDeck{slides: slides[:1]}.file().Streams()
	streams["PowerPoint Document"] = streams["PowerPoint Document"][:40]
	doc = mustExtract(tt, cfbtest.Compound(streams), nil)
	if _, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnPartFailed); !ok || len(doc.Parts) != 1 {
		tt.Errorf("parts: %+v", doc.Parts)
	}
}

// richDeck is a presentation with something of most of what is read, for
// the fuzzer to start from.
func richDeck() pptDeck {
	group, _ := t.PPTPictures(t.PNG(4, 3))
	body := "One\rTwo \uf0e0 there\rThree *"
	return pptDeck{
		doc: [][]byte{
			t.PPTContainer(t.PPTEnvironment, 0, t.PPTContainer(t.PPTFonts, 0, t.PPTFont(0, "Arial"), t.PPTFont(1, "Wingdings"))),
			group,
			t.PPTContainer(t.PPTHeadFoot, 3, t.PPTHeadFootAtom(0x2D), t.PPTCString(0, "March 2004"), t.PPTCString(2, "Confidential")),
			t.PPTContainer(t.PPTHeadFoot, 4, t.PPTHeadFootAtom(0x10), t.PPTCString(1, "Notes header")),
			t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, "https://example.com/there"), t.PPTExObj(1, 4, 40)),
			t.PPTContainer(t.PPTList, 0, t.PPTTags("___PPT9", t.PPTOutlineNumbers(256, 1, t.PPTAutoNumbers([3]int{1, 3, 1}, [3]int{0, -1, 0})))),
		},
		master: [][]byte{
			t.PPTMasterStyle(1, t.PPTParaRun{Bullet: 1, Char: 'n', Font: 1}, t.PPTParaRun{Bullet: 1, Char: '\u2013', Font: 0}),
			t.PPTShapes(
				t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The Company")}.Bytes(),
				t.PPTShape{Top: 150, Left: 5000, Right: 5600, Bottom: 450, Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
				t.PPTShape{Top: 4000, Left: 2000, Right: 3500, Bottom: 4200, Placeholder: 9, Text: t.PPTText(4, "*", t.PPTField(0x0FFA, 0))}.Bytes(),
				t.PPTShape{Top: 4000, Left: 5000, Right: 5600, Bottom: 4200, Placeholder: 8, Text: t.PPTText(4, "Page *", t.PPTField(0x0FD8, 5))}.Bytes(),
			),
		},
		slides: []pptSlide{{
			outline: t.Cat(t.PPTText(0, "A title"), t.PPTText(1, body, t.PPTStyle(
				[]t.PPTParaRun{{Count: 4, Font: -1}, {Count: 12, Level: 1, Font: -1}, {Count: 8, Bullet: 1, Char: '*', Font: 0}},
				[]t.PPTCharRun{{Count: 8, Font: 0, Sym: -1}, {Count: 1, Font: 1, Sym: -1}, {Count: 15, Font: 0, Sym: -1, Ext: 1}}),
				t.PPTField(0x0FD8, 22), t.PPTLink(7, 4, 4, 7))),
			shapes: [][]byte{
				t.PPTShape{Top: 200, Left: 400, Right: 5000, Bottom: 800, Placeholder: 13, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 1000, Left: 400, Right: 5000, Bottom: 3000, Placeholder: 14, OutlineRef: 2}.Bytes(),
				t.PPTShape{Top: 3200, Left: 400, Right: 2000, Bottom: 3600, Text: t.PPTTextBytes(4, "A box\rof two paragraphs"),
					Data: t.PPTTags("___PPT9", t.PPTAutoNumbers([3]int{1, 9, 3})), Props: []t.ArtProp{{ID: 0x03BF, Value: 0x00020002}}}.Bytes(),
				t.PPTShape{Top: 3300, Left: 3000, Right: 4000, Bottom: 4000, Data: t.PPTExObjRef(1), Props: []t.ArtProp{{ID: 0x0104, Value: 1}, {ID: 0x0381, Text: "a chart"}}}.Bytes(),
				t.PPTGroup(
					t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 800, Left: 800, Right: 2400, Bottom: 1600, Props: []t.ArtProp{{ID: 0x039F, Value: 1}}},
					t.PPTShape{Child: &[4]int32{0, 0, 100, 50}, Text: t.PPTText(4, "a")},
					t.PPTShape{Child: &[4]int32{100, 0, 200, 50}, Text: t.PPTText(4, "b")},
				),
			},
			records: [][]byte{t.PPTCommentOn("Ada", "Check this figure", 2004, 3, 9, 14, 30), t.PPTHidden()},
			notes: t.PPTShapes(
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Say this first.\rThen this.")}.Bytes(),
				t.PPTShape{Top: 1000, Left: 100, Right: 900, Bottom: 1100, Text: t.PPTText(4, "An aside, page *", t.PPTField(0x0FD8, 14))}.Bytes(),
				t.PPTGroup(
					t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 1200, Left: 800, Right: 2400, Bottom: 1600, Props: []t.ArtProp{{ID: 0x039F, Value: 1}}},
					t.PPTShape{Child: &[4]int32{0, 0, 100, 50}, Text: t.PPTText(4, "c")},
					t.PPTShape{Child: &[4]int32{100, 0, 200, 50}, Text: t.PPTText(4, "d")},
				),
				t.PPTShape{Top: 2000, Left: 100, Right: 900, Bottom: 2500, Data: t.PPTExObjRef(1), Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
			),
			layout: 1,
		}},
		notesMaster: t.PPTShapes(
			t.PPTShape{Top: 0, Left: 100, Right: 2000, Bottom: 200, Placeholder: 10, Text: t.PPTText(4, "*", t.PPTField(0x0FF9, 0))}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Page *", t.PPTField(0x0FD8, 5))}.Bytes(),
			t.PPTShape{Top: 100, Left: 5000, Right: 5600, Bottom: 400, Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
		),
	}
}

// What a hostile presentation can make the reader do is bounded by the
// limits on what a document may hold, not by what the file repeats: a
// master's text that comes to nothing on every slide, and one chart
// shown by thousands of shapes.
func TestPresentationWorstCases(tt *testing.T) {
	// A master with a thousand texts that are a field with nothing to put
	// in it, and a thousand slides that follow it.
	var texts [][]byte
	for i := 0; i < 1000; i++ {
		texts = append(texts, t.PPTShape{Top: int16(i + 1), Left: 100, Right: 900, Bottom: int16(i + 2), Text: t.PPTText(4, "*", t.PPTField(0x0FF7, 0))}.Bytes())
	}
	slides := make([]pptSlide, 1000)
	for i := range slides {
		slides[i] = pptSlide{layout: 1}
	}
	data := pptDeck{master: [][]byte{t.PPTShapes(texts...)}, slides: slides}.bytes()
	start := time.Now()
	doc, err := extract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 1 << 20}})
	if err != nil {
		tt.Fatal(err)
	}
	cut := 0
	for i := range doc.Parts {
		if _, ok := warning(doc.Parts[i].Warnings, gofastcore.WarnLimitExceeded); ok {
			cut++
		}
	}
	if cut == 0 || time.Since(start) > 20*time.Second {
		tt.Errorf("a master's empty texts: %d slides cut, %v", cut, time.Since(start))
	}

	// One chart, shown by three thousand shapes: each showing is charged
	// to what the document may decode.
	graph := t.BookFile(t.Workbook(nil, t.Sheet{Name: "Graph", Kind: 2, Records: [][]byte{
		t.Rec(0x0004, t.Cat(t.U16(0, 1), []byte{0, 0, 0, 1, 0}, []byte("a"))...),
		t.Rec(0x0003, t.Cat(t.U16(1, 1), []byte{0, 0, 0}, t.F64(1))...),
		t.Rec(0x1002, make([]byte, 16)...), t.Rec(0x1033), t.Rec(0x1034),
	}}))
	var shapes [][]byte
	for i := 0; i < 3000; i++ {
		shapes = append(shapes, t.PPTShape{Top: 800, Left: 800, Right: 4000, Bottom: 3200, Data: t.PPTExObjRef(1)}.Bytes())
	}
	deck := pptDeck{
		doc:     [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 4, 40))},
		objects: map[uint32][]byte{40: t.PPTStorage(graph, false)},
		slides:  []pptSlide{{layout: 1, shapes: shapes}},
	}
	start = time.Now()
	doc, err = extract(deck.bytes(), &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 1 << 20}})
	if err != nil {
		tt.Fatal(err)
	}
	charts := 0
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrRole] == gofastcore.RoleChart {
			charts++
		}
	}
	_, limited := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded)
	if charts == 0 || charts >= 3000 || !limited || time.Since(start) > 20*time.Second {
		tt.Errorf("one chart in 3000 shapes: %d read, limited %v, %v; warnings %+v", charts, limited, time.Since(start), doc.Parts[0].Warnings)
	}
}

// A table takes the name of its group (wzName), as go-fast-ooxml gives
// a table its frame's name: cleaned, held to the length of a name with
// what a cut loses said by limit.exceeded. A group with no name, or a
// name that is only space, gives the table no name.
func TestPresentationTableName(tt *testing.T) {
	cell := func(x, y int32, text string) t.PPTShape {
		return t.PPTShape{Child: &[4]int32{x, y, x + 100, y + 50}, Text: t.PPTText(4, text)}
	}
	table := func(top int16, first string, props ...t.ArtProp) []byte {
		return t.PPTGroup(
			t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: top, Left: 800, Right: 2400, Bottom: top + 400,
				Props: append([]t.ArtProp{{ID: 0x039F, Value: 1}}, props...)},
			cell(0, 0, first), cell(100, 0, "b"),
		)
	}
	long := strings.Repeat("N", 4<<10+10)
	deck := pptDeck{slides: []pptSlide{{
		shapes: [][]byte{
			table(800, "named", t.ArtProp{ID: 0x0380, Text: "  Table 3\t"}),
			table(1600, "unnamed"),
			table(2400, "space", t.ArtProp{ID: 0x0380, Text: " \t "}),
			table(3200, "long", t.ArtProp{ID: 0x0380, Text: long}),
		},
		layout: 1,
	}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	p := &doc.Parts[0]
	if len(p.Blocks) != 4 {
		tt.Fatalf("blocks: %+v", p.Blocks)
	}
	want := []string{"Table 3", "", "", long[:4<<10]}
	for i, b := range p.Blocks {
		name, ok := b.Attrs[gofastcore.AttrName]
		if b.Kind != gofastcore.KindTable || name != want[i] || ok != (want[i] != "") {
			tt.Errorf("%d: %s %q (%v), want %q", i, b.Kind, name, ok, want[i])
		}
	}
	w, ok := warning(p.Warnings, gofastcore.WarnLimitExceeded)
	if !ok || !strings.Contains(w.Message, "name") {
		tt.Errorf("the cut name: %+v", p.Warnings)
	}
}

// A sound or a video is counted once where it is shown, as go-fast-ooxml
// counts a clip: one a notes page shows and no slide does is an "audio or
// video clip in speaker notes" and not one of the list's sounds and
// videos besides; one a slide shows is one of those, and its notes page
// counts it as well, as a place it is shown; one shown nowhere is counted
// with the list, once. A notes page no slide names is never read.
func TestNotesClipsCountedOnce(tt *testing.T) {
	clip := func(typ uint16, id uint32) []byte {
		return t.PPTContainer(typ, 0, t.PPTAtom(0x1004, 0, t.U32(id, 0)...))
	}
	shape := func(top int16, id uint32) []byte {
		return t.PPTShape{Top: top, Left: 100, Right: 900, Bottom: top + 300, Data: t.PPTExObjRef(id)}.Bytes()
	}
	title := t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0,
			t.PPTContainer(0x1006, 0, t.PPTContainer(0x1005, 0, t.PPTAtom(0x1004, 0, t.U32(5, 0)...))), // a video, on notes only
			clip(0x1010, 6), // a linked sound, on a slide and its notes
			clip(0x1007, 7), // a video, shown nowhere
		)},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{title, shape(600, 6)},
				notes: t.PPTShapes(shape(400, 5), shape(800, 6)), layout: 1},
		},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "2 audio or video clips, 2 audio or video clips in speaker notes" {
		tt.Errorf("unread content: %+v", doc.Warnings)
	}
}

// What the notes master shows besides text (pictures, charts, sounds and
// videos, other objects) is counted by the kinds of a notes page, once
// for the notes master however many notes pages there are, as
// go-fast-ooxml counts it; before, nowhere. A clip only the notes master
// shows is not counted among the presentation's videos besides, and a
// chart only it shows is listed with the embedded files, as one only a
// notes page shows is. Its placeholders (the picture of the slide, the
// date) are not counted.
func TestNotesMasterContentCounted(tt *testing.T) {
	storage := t.PPTStorage(cfbtest.Compound(map[string][]byte{"\x01CompObj": make([]byte, 40)}), false)
	picture := []t.ArtProp{{ID: 0x0104, Value: 1}}
	shape := func(top int16, data []byte, props []t.ArtProp) []byte {
		return t.PPTShape{Top: top, Left: 100, Right: 900, Bottom: top + 300, Data: data, Props: props}.Bytes()
	}
	notes := func(text string) []byte {
		return t.PPTShapes(t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, text)}.Bytes())
	}
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, 0, 41), t.PPTExObj(3, 4, 44),
			t.PPTContainer(0x1006, 0, t.PPTContainer(0x1005, 0, t.PPTAtom(0x1004, 0, t.U32(5, 0)...)))),
		},
		objects: map[uint32][]byte{41: storage, 44: storage},
		notesMaster: t.PPTShapes(
			// The picture of the slide, a placeholder: not counted.
			t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 5, Props: picture}.Bytes(),
			shape(1000, nil, picture),
			shape(1400, t.PPTExObjRef(1), picture),
			shape(1800, t.PPTExObjRef(3), picture),
			shape(2200, t.PPTExObjRef(5), nil),
		),
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
				notes: notes("First"), layout: 1},
			{outline: t.PPTText(0, "Two"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
				notes: notes("Second"), layout: 1},
		},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	want := "1 audio or video clip in speaker notes, 1 chart in speaker notes, 1 object in speaker notes, 1 picture in speaker notes"
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != want {
		tt.Errorf("unread content: %+v", doc.Warnings)
	}
	var names []string
	for _, c := range doc.Children {
		names = append(names, c.Source.Name)
	}
	if got := strings.Join(names, " "); got != "object41 object44" {
		tt.Errorf("embedded files: %s", got)
	}
}

// An action that is active content is counted once for each link, as
// go-fast-ooxml counts it and as core counts places: a link the file
// writes in two runs (an InteractiveInfo and a range each, the ranges one
// after the other, the actions the same) is one; the same action on two
// separate ranges, or two actions on ranges one after the other, are two.
// A shape whose click and mouse-over both start a program is one place.
// An action on a master is counted once, however many slides show it,
// and once when a text of the master with fields is read again for each
// slide.
func TestActionsCountedPerLink(tt *testing.T) {
	text := "Open the report and the other one"
	run := func(id uint32, from, to uint32) []byte { return t.PPTLinkTo(id, 4, 0x0A, from, to) }
	hover := func(id uint32) []byte {
		return t.PPTContainer(t.PPTInteractive, 1, t.PPTAtom(0x0FF3, 0, t.Cat(t.U32(0, id), []byte{2, 0, 0, 0, 0, 0, 0, 0})...),
			t.PPTCString(2, "tool.exe"))
	}
	title := func(n int) []byte {
		return t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: n}.Bytes()
	}
	cases := []struct {
		name  string
		shape []byte
		want  int
	}{
		{"one link in two runs", t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, text, run(1, 5, 8), run(1, 8, 15))}.Bytes(), 1},
		{"one action on two ranges apart", t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, text, run(1, 5, 8), run(1, 20, 25))}.Bytes(), 2},
		{"two actions one after the other", t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, text, run(1, 5, 15), run(2, 15, 25))}.Bytes(), 2},
		{"a click and a mouse-over on a shape", t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 600, Text: t.PPTText(4, "Run"),
			Data: t.Cat(t.PPTRun(2, 0, "tool.exe", true), hover(3))}.Bytes(), 1},
	}
	for _, c := range cases {
		deck := pptDeck{
			doc:    [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(1, "report.doc"), t.PPTHyperlink(2, "other.doc"), t.PPTHyperlink(3, "tool.exe"))},
			slides: []pptSlide{{outline: t.PPTText(0, "One"), shapes: [][]byte{title(1), c.shape}, layout: 1}},
		}
		doc := mustExtract(tt, deck.bytes(), nil)
		w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent)
		want := strconv.Itoa(c.want) + " actions that start a program"
		if c.want == 1 {
			want = "1 action that starts a program, opens a file or runs a macro (read as text into the stored part); none of it is run"
		}
		if !strings.HasPrefix(w.Message, want) {
			tt.Errorf("%s: %q, want %q", c.name, w.Message, want)
		}
	}
	// On a master, shown by three slides: one action for each of its two
	// texts. The second has a field, and is read again for each slide.
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(1, "report.doc"))},
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The report", run(1, 4, 10))}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Slide * report", t.PPTField(0x0FD8, 6), run(1, 8, 14))}.Bytes(),
		)},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{title(1)}, layout: 1},
			{outline: t.PPTText(0, "Two"), shapes: [][]byte{title(1)}, layout: 1},
			{outline: t.PPTText(0, "Three"), shapes: [][]byte{title(1)}, layout: 1},
		},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !strings.HasPrefix(w.Message, "2 actions") {
		tt.Errorf("on a master: %q", w.Message)
	}
	// What they would run is the same file: a block for each action, on
	// every slide that shows the master's texts (A15), each with its own
	// place, and not twice on the slides that read the master's text
	// again; counted once all the same (above).
	var given []string
	places := map[int64]bool{}
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredMacro {
				given = append(given, p.Kind.String()+" "+b.Text)
				places[b.Loc.Offset] = b.Loc.Length > 0
			}
		}
	}
	if want := slices.Repeat([]string{"slide Action open file: report.doc"}, 6); !slices.Equal(given, want) || len(places) != 2 {
		tt.Errorf("on a master: %q (%v), want %q", given, places, want)
	}
}

// A presentation with no record of what notes pages show at head and foot
// (NotesHeadersFootersContainer, optional in [MS-PPT], which says nothing
// of what holds without it) gives the notes master's header and footer as
// shown, as go-fast-ooxml gives them where a .pptx notes master has no
// p:hf; with the record, they are hidden where it says so.
func TestNotesHeaderFooterWithoutRecord(tt *testing.T) {
	master := t.PPTShapes(
		t.PPTShape{Top: 0, Left: 100, Right: 2000, Bottom: 200, Placeholder: 10, Text: t.PPTText(4, "Course 101")}.Bytes(),
		t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Placeholder: 9, Text: t.PPTText(4, "Draft")}.Bytes(),
	)
	slide := pptSlide{outline: t.PPTText(0, "One"),
		shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()},
		notes:  t.PPTShapes(t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Say this.")}.Bytes()),
		layout: 1}
	without := pptDeck{notesMaster: master, slides: []pptSlide{slide}}
	doc := mustExtract(tt, without.bytes(), nil)
	wantLines(tt, "no record", slideLines(&doc.Parts[0]), []string{
		"heading1 One", "note Say this. type=speaker", "header Course 101", "footer Draft",
	})
	// The record shows neither.
	with := pptDeck{doc: [][]byte{t.PPTContainer(t.PPTHeadFoot, 4, t.PPTHeadFootAtom(0))}, notesMaster: master, slides: []pptSlide{slide}}
	doc = mustExtract(tt, with.bytes(), nil)
	wantLines(tt, "a record that shows neither", slideLines(&doc.Parts[0]), []string{
		"heading1 One", "note Say this. type=speaker", "header hidden Course 101", "footer hidden Draft",
	})
}

// The shapes of a slide are read in go-fast-core's order, as go-fast-ooxml
// reads a slide: the title first; then a top-level shape or group as one
// unit, from the top down, and left to right among units that start
// beside each other (above the middle of the first); what lies outside
// the slide after what is on it. A group's shapes are read together, in
// the same order. Before, every shape was sorted by its top, then its
// left: title, off, right, left, group top, beside, group bottom.
func TestSlideReadingOrder(tt *testing.T) {
	text := func(s string) []byte { return t.PPTText(4, s) }
	deck := pptDeck{slides: []pptSlide{{
		outline: t.PPTText(0, "Title"),
		shapes: [][]byte{
			t.PPTShape{Top: 50, Left: 6000, Right: 6500, Bottom: 300, Text: text("off")}.Bytes(),
			t.PPTShape{Top: 1000, Left: 100, Right: 2000, Bottom: 1600, Text: text("left")}.Bytes(),
			t.PPTShape{Top: 900, Left: 3000, Right: 5000, Bottom: 1300, Text: text("right")}.Bytes(),
			t.PPTGroup(
				t.PPTShape{Group: &[4]int32{0, 0, 1000, 1000}, Top: 2000, Left: 100, Right: 1100, Bottom: 3000},
				t.PPTShape{Child: &[4]int32{0, 900, 1000, 1000}, Text: text("group bottom")},
				t.PPTShape{Child: &[4]int32{0, 0, 1000, 100}, Text: text("group top")},
			),
			t.PPTShape{Top: 2400, Left: 3000, Right: 5000, Bottom: 2600, Text: text("beside")}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 900, Bottom: 4300, Placeholder: 13, OutlineRef: 1}.Bytes(),
		},
		layout: 1,
	}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		got = append(got, b.Text)
	}
	wantLines(tt, "order", got, []string{"Title", "left", "right", "group top", "group bottom", "beside", "off"})
}

// A text of the outline ends at the header of the next ([MS-PPT]
// 2.9.78: the index counts TextHeaderAtom records after the slide's
// SlidePersistAtom). An empty title, a header with no characters, is
// empty: it does not take the body's text that follows it, which gave
// the body twice, once as the slide's title.
func TestEmptyTitleInOutline(tt *testing.T) {
	deck := pptDeck{slides: []pptSlide{{
		outline: t.Cat(t.PPTAtom(0x0F9F, 0, t.U32(0)...), t.PPTText(1, "First point\rSecond point")),
		shapes: [][]byte{
			t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
			t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 14, OutlineRef: 2}.Bytes(),
		},
		layout: 1,
	}}}
	doc := mustExtract(tt, deck.bytes(), nil)
	p := &doc.Parts[0]
	for _, b := range p.Blocks {
		if b.Kind == gofastcore.KindHeading {
			tt.Errorf("a title: %q", b.Text)
		}
	}
	if p.Name == "First point Second point" {
		tt.Errorf("the slide is named after its body: %q", p.Name)
	}
	var texts []string
	for _, b := range p.Blocks {
		texts = append(texts, b.Text)
	}
	wantLines(tt, "blocks", texts, []string{"First point", "Second point"})
}

// The handout master's header, footer and own text are given once, with
// the first slide, as go-fast-ooxml gives a .pptx handout master; its
// date and page number placeholders are not given. A footer the notes
// record (which handouts share) does not show is declared hidden.
func TestHandoutMaster(tt *testing.T) {
	handout := t.PPTShapes(
		t.PPTShape{Top: 0, Left: 100, Right: 2000, Bottom: 200, Placeholder: 10, Text: t.PPTText(4, "Course handout")}.Bytes(),
		t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Placeholder: 9, Text: t.PPTText(4, "Author name")}.Bytes(),
		t.PPTShape{Top: 4000, Left: 3000, Right: 4000, Bottom: 4200, Placeholder: 7, Text: t.PPTText(4, "1 May")}.Bytes(),
	)
	slide := func(title string) pptSlide {
		return pptSlide{outline: t.PPTText(0, title), layout: 1,
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}}
	}
	deck := pptDeck{handout: handout, slides: []pptSlide{slide("One"), slide("Two")},
		doc: [][]byte{t.PPTContainer(t.PPTHeadFoot, 4, t.PPTHeadFootAtom(0x10))}}
	doc := mustExtract(tt, deck.bytes(), nil)
	wantLines(tt, "first slide", slideLines(&doc.Parts[0]), []string{"heading1 One", "header Course handout", "footer hidden Author name"})
	wantLines(tt, "second slide", slideLines(&doc.Parts[1]), []string{"heading1 Two"})
}

// A compressed object whose bytes do not expand is damaged, not over a
// limit: a chart read with its slide, and an embedded object listed or
// handed on, under the default limits and under a low one.
func TestPresentationDamagedCompressedObject(tt *testing.T) {
	broken := compressedStorage(4096, []byte{0x78, 0x9C, 0xFF, 0xFF, 0xFF, 0xFF})
	for _, c := range []struct {
		name string
		kind uint32
		opts *gofastcore.Options
	}{
		{"chart", 4, nil},
		{"chart, low limit", 4, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 1 << 20}}},
		{"object listed", 0, nil},
		{"object handed on", 0, &gofastcore.Options{Child: extractChild}},
		{"object handed on, low limit", 0, &gofastcore.Options{Child: extractChild, Limits: gofastcore.Limits{MaxDecodedBytes: 1 << 20}}},
	} {
		data := pptOneSlide([][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTExObj(1, c.kind, 40))}, map[uint32][]byte{40: broken}, 1)
		doc := mustExtract(tt, data, c.opts)
		var damaged, limited bool
		var all []gofastcore.Warning
		doc.Walk(func(d *gofastcore.Document, depth int) bool {
			for _, w := range d.AllWarnings() {
				damaged = damaged || w.Code == gofastcore.WarnInputStreamDamaged
				limited = limited || w.Code == gofastcore.WarnLimitExceeded
				all = append(all, w)
			}
			return true
		})
		if !damaged || limited {
			tt.Errorf("%s: damaged %v, limited %v: %+v", c.name, damaged, limited, all)
		}
	}
}

// What a limit on decoded bytes leaves of a presentation is the same for
// any number of workers: the reading in order that a limit brings about
// has the whole budget, not what the workers left of it. Each slide shows
// a chart kept compressed; the limit holds a few of them.
func TestPresentationDecodeLimitWorkers(tt *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(make([]byte, 100<<10))
	w.Close()
	stored := compressedStorage(100<<10, z.Bytes())
	const n = 16
	var list [][]byte
	objects := map[uint32][]byte{}
	slides := make([]pptSlide, n)
	for i := 0; i < n; i++ {
		id := uint32(i + 1)
		list = append(list, t.PPTExObj(id, 4, 40+id))
		objects[40+id] = stored
		slides[i] = pptSlide{layout: 1, shapes: [][]byte{
			t.PPTShape{Top: 100, Left: 800, Right: 4000, Bottom: 600, Data: t.PPTExObjRef(id)}.Bytes(),
			t.PPTShape{Top: 700, Left: 800, Right: 4000, Bottom: 900, Text: t.PPTText(4, fmt.Sprintf("slide %d", i+1))}.Bytes(),
		}}
	}
	data := pptDeck{doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, list...)}, objects: objects, slides: slides}.bytes()
	read := func(workers int) string {
		doc := mustExtract(tt, data, &gofastcore.Options{Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: 450 << 10}})
		j, err := json.Marshal(doc)
		if err != nil {
			tt.Fatal(err)
		}
		return string(j)
	}
	one := read(1)
	if !strings.Contains(one, gofastcore.WarnLimitExceeded) {
		tt.Fatal("the limit was not met")
	}
	for i := 0; i < 20; i++ {
		if got := read(8); got != one {
			tt.Fatalf("reading %d with 8 workers differs from one with 1:\n%.2000s\n%.2000s", i, got, one)
		}
	}
}

// A table of a master's own is on every slide that follows it, as its
// text and pictures are, with the place of its group's record; it was
// left out (A15).
func TestMasterTable(tt *testing.T) {
	cell := func(x, y int32, text string) t.PPTShape {
		return t.PPTShape{Child: &[4]int32{x, y, x + 100, y + 50}, Text: t.PPTText(4, text)}
	}
	deck := pptDeck{
		master: [][]byte{t.PPTShapes(t.PPTGroup(
			t.PPTShape{Group: &[4]int32{0, 0, 200, 100}, Top: 3600, Left: 800, Right: 2400, Bottom: 4200,
				Props: []t.ArtProp{{ID: 0x039F, Value: 1}}},
			cell(0, 0, "Region"), cell(100, 0, "Code"), cell(0, 50, "North"), cell(100, 50, "N1"),
		))},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1},
			{outline: t.PPTText(0, "Two"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1, alone: true},
		},
	}
	streams := deck.file().Streams()
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	wantLines(tt, "slide 1", slideLines(&doc.Parts[0]), []string{"heading1 One", "table  Region|Code/North|N1"})
	wantLines(tt, "slide 2", slideLines(&doc.Parts[1]), []string{"heading1 Two", "table hidden  Region|Code/North|N1"})
	data := streams["PowerPoint Document"]
	b := doc.Parts[0].Blocks[1]
	if at := b.Loc.Offset; b.Loc.Path != "PowerPoint Document" || b.Loc.Length < 8 || at+b.Loc.Length > int64(len(data)) ||
		binary.LittleEndian.Uint16(data[at+2:]) != 0xF003 || b.Loc.BBox == (gofastcore.Rect{}) {
		tt.Errorf("table's place %+v", b.Loc)
	}
}

// A title master that does not show its master's shapes: what the master
// has of its own is given on its slides declared hidden, and what the
// title master repeats of it, in the same place, is then given twice,
// its own copy shown (A15).
func TestTitleMasterHidesItsMaster(tt *testing.T) {
	deck := pptDeck{
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The Company")}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Confidential")}.Bytes(),
		)},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1},
		},
	}
	objects := deck.all()
	// A title master (persist 5) that follows the master but does not
	// show its shapes, and repeats one of them; the slide follows it.
	const titleID = masterID + 1
	objects[5] = t.PPTContainer(t.PPTSlide, 0, t.PPTSlideAtom(0, masterID, 0, false), t.PPTShapes(
		t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "The Company")}.Bytes(),
		t.PPTShape{Top: 300, Left: 100, Right: 2000, Bottom: 500, Text: t.PPTText(4, "Title page")}.Bytes(),
	))
	objects[10] = t.PPTContainer(t.PPTSlide, 0, t.PPTSlideAtom(0, titleID, 0, true), t.PPTShapes(
		t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 15, OutlineRef: 1}.Bytes()))
	// The document's list of masters names the title master too.
	objects[pptDoc] = t.PPTContainer(t.PPTDocument, 0, t.PPTDocumentAtom(5760, 4320, 1, false),
		t.PPTContainer(t.PPTSlideList, 1, t.PPTSlidePersist(pptMaster, masterID), t.PPTSlidePersist(5, titleID)),
		t.PPTContainer(t.PPTSlideList, 0, t.PPTSlidePersist(10, 256), t.PPTText(6, "One")))
	var f t.PPTFile
	f.Edit(pptDoc, objects)
	doc := mustExtract(tt, cfbtest.Compound(f.Streams()), nil)
	wantLines(tt, "slide", slideLines(&doc.Parts[0]), []string{
		"heading1 One", "header The Company", "header Title page", "header hidden The Company", "footer hidden Confidential",
	})
}

// What the actions of the notes master's shapes would run is given after
// what every notes page shows, with the page; the handout master's with
// the first slide, after what it puts there; a header the notes page has
// of its own takes the place of the master's, and its action too. The
// action of a placeholder no page shows (the notes master's body) is in
// the stored part. Each is counted once (A15).
func TestPaperMasterActions(tt *testing.T) {
	notes := func(text string, header bool) []byte {
		shapes := [][]byte{t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, text)}.Bytes()}
		if header {
			shapes = append(shapes, t.PPTShape{Top: 0, Left: 100, Right: 900, Bottom: 100, Placeholder: 10, Text: t.PPTText(4, "Own header")}.Bytes())
		}
		return t.PPTShapes(shapes...)
	}
	slide := func(title string, notes []byte) pptSlide {
		return pptSlide{outline: t.PPTText(0, title), layout: 1, notes: notes,
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}}
	}
	deck := pptDeck{
		notesMaster: t.PPTShapes(
			t.PPTShape{Top: 0, Left: 100, Right: 2000, Bottom: 200, Placeholder: 10, Text: t.PPTText(4, "Board pack"), Data: t.PPTRun(1, 0, "Header", true)}.Bytes(),
			t.PPTShape{Top: 400, Left: 100, Right: 2000, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, "Click to edit"), Data: t.PPTRun(1, 0, "Body", true)}.Bytes(),
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Draft"), Data: t.PPTRun(1, 0, "Draft", true)}.Bytes(),
		),
		handout: t.PPTShapes(
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Handed out"), Data: t.PPTRun(1, 0, "Handout", true)}.Bytes(),
		),
		slides: []pptSlide{slide("One", notes("Say one.", false)), slide("Two", nil), slide("Three", notes("Say three.", true))},
	}
	doc := mustExtract(tt, deck.bytes(), nil)
	if len(doc.Parts) != 4 {
		tt.Fatalf("%d parts", len(doc.Parts))
	}
	wantLines(tt, "slide 1", slideLines(&doc.Parts[0]), []string{
		"heading1 One", "note Say one. type=speaker", "header Board pack", "footer Draft",
		"code Action run macro: Header", "code Action run macro: Draft",
		"footer Handed out", "code Action run macro: Handout",
	})
	wantLines(tt, "slide 2", slideLines(&doc.Parts[1]), []string{"heading1 Two"})
	wantLines(tt, "slide 3", slideLines(&doc.Parts[2]), []string{
		"heading1 Three", "note Say three. type=speaker", "header Own header", "footer Draft", "code Action run macro: Draft",
	})
	wantLines(tt, "stored", slideLines(&doc.Parts[3]), []string{"code Action run macro: Body"})
	if w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !strings.HasPrefix(w.Message, "4 actions") {
		tt.Errorf("active content: %q", w.Message)
	}
	// Each block from the notes master or the handout master records its
	// record's place.
	for _, b := range doc.Parts[0].Blocks[2:] {
		if b.Loc.Path != "PowerPoint Document" || b.Loc.Length == 0 {
			tt.Errorf("%q: place %+v", b.Text, b.Loc)
		}
	}
}

// What a master puts on slides that do not show it is hidden on each of
// them, read by several workers at once: each copy has spans of its own,
// so marking one hidden writes nothing the master's other copies share;
// the shown copies keep their link. Run under -race.
func TestMasterSpansOnSlidesThatHideIt(tt *testing.T) {
	text := "See the report"
	var slides []pptSlide
	for i := range 16 {
		slides = append(slides, pptSlide{outline: t.PPTText(0, "Slide"), layout: 1, alone: i%2 == 1,
			shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}})
	}
	deck := pptDeck{
		doc: [][]byte{t.PPTContainer(t.PPTExObjList, 0, t.PPTHyperlink(7, "https://example.com/report"))},
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, text, t.PPTLink(7, 4, 8, 14))}.Bytes(),
		)},
		slides: slides,
	}
	doc := mustExtract(tt, deck.bytes(), &gofastcore.Options{Spans: true, Workers: 4})
	for _, p := range doc.Parts {
		b := p.Blocks[len(p.Blocks)-1]
		hidden := p.Number%2 == 0
		if b.Text != text || len(b.Spans) != 1 || b.Spans[0].Href != "https://example.com/report" || hidden != (b.Display == gofastcore.DisplayHidden) {
			tt.Errorf("slide %d: %+v", p.Number, b)
		}
	}
}

// A master no slide follows (A15), with Options.UnusedMasters: its text,
// pictures and tables are in the stored part as `master`, with the name
// its record gives it, each with its place, a field keeping the
// character the file writes for it (no slide gives it a number); then
// what the actions of its shapes would run, as macros. Its placeholders
// are filled only by a slide and are not given; what the actions of its
// title placeholder would run is with the other placeholders'. A master
// a slide follows is not stored. Without the option, the default, it is
// not read: nothing of it is given, and its actions are not counted
// (#126 gave them in the stored part).
func TestUnusedMasterStored(tt *testing.T) {
	deck := pptDeck{
		master: [][]byte{t.PPTShapes(t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "Used master")}.Bytes())},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes()}, layout: 1},
		},
	}
	objects := deck.all()
	const spareID = masterID + 1
	objects[5] = t.PPTContainer(t.PPTMainMaster, 0, t.PPTSlideAtom(1, 0, 0, false), t.PPTShapes(
		t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "Spare", t.PPTRun(1, 0, "Spare", true))}.Bytes(),
		t.PPTShape{Top: 4000, Left: 100, Right: 2000, Bottom: 4200, Text: t.PPTText(4, "Page *", t.PPTField(0x0FD8, 5))}.Bytes(),
		t.PPTShape{Top: 4000, Left: 5000, Right: 5600, Bottom: 4200, Placeholder: 8, Text: t.PPTText(4, "Number *", t.PPTField(0x0FD8, 7))}.Bytes(),
		t.PPTShape{Top: 200, Left: 400, Right: 5000, Bottom: 800, Placeholder: 1, Text: t.PPTText(0, "Click to edit the title"), Data: t.PPTRun(1, 0, "OnSpareTitle", true)}.Bytes(),
	), t.PPTCString(2, "Spare Design"))
	objects[pptDoc] = t.PPTContainer(t.PPTDocument, 0, t.PPTDocumentAtom(5760, 4320, 1, false),
		t.PPTContainer(t.PPTSlideList, 1, t.PPTSlidePersist(pptMaster, masterID), t.PPTSlidePersist(5, spareID)),
		t.PPTContainer(t.PPTSlideList, 0, t.PPTSlidePersist(10, 256), t.PPTText(0, "One")))
	var f t.PPTFile
	f.Edit(pptDoc, objects)
	streams := f.Streams()
	off := mustExtract(tt, cfbtest.Compound(streams), nil)
	if len(off.Parts) != 1 {
		tt.Fatalf("without UnusedMasters: %d parts", len(off.Parts))
	}
	wantLines(tt, "slide", slideLines(&off.Parts[0]), []string{"heading1 One", "header Used master"})
	if _, ok := warning(off.Warnings, gofastcore.WarnInputActiveContent); ok {
		tt.Errorf("without UnusedMasters: warnings %+v", off.Warnings)
	}
	doc := mustExtract(tt, cfbtest.Compound(streams), &gofastcore.Options{UnusedMasters: true})
	if len(doc.Parts) != 2 {
		tt.Fatalf("%d parts", len(doc.Parts))
	}
	wantLines(tt, "slide", slideLines(&doc.Parts[0]), []string{"heading1 One", "header Used master"})
	stored := doc.Parts[1]
	wantLines(tt, "stored", slideLines(&stored), []string{"code Action run macro: OnSpareTitle", "header Spare", "footer Page *", "code Action run macro: Spare"})
	if w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !strings.HasPrefix(w.Message, "2 actions") {
		tt.Errorf("active content: %q", w.Message)
	}
	data := streams["PowerPoint Document"]
	for i, b := range stored.Blocks[1:3] {
		if b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMaster || b.Attrs[gofastcore.AttrName] != "Spare Design" {
			tt.Errorf("block %d attrs %v", i, b.Attrs)
		}
		if at := b.Loc.Offset; b.Loc.Path != "PowerPoint Document" || b.Loc.Length < 8 || at+b.Loc.Length > int64(len(data)) ||
			binary.LittleEndian.Uint16(data[at+2:]) != 0xF004 || b.Loc.BBox == (gofastcore.Rect{}) {
			tt.Errorf("block %d place %+v", i, b.Loc)
		}
	}
	for _, i := range []int{0, 3} {
		if got := stored.Blocks[i].Attrs[gofastcore.AttrStored]; got != gofastcore.StoredMacro {
			tt.Errorf("action %d stored %q", i, got)
		}
	}
	if err := doc.Validate(); err != nil {
		tt.Error(err)
	}
}

// A slide's blocks are given in one array made for them, and those of
// its notes page in one more, rather than in arrays each twice the last
// as they are added: no more room than the blocks given take, but what
// the allocator rounds an array up to.
func TestSlideBlocksInOneArray(tt *testing.T) {
	paras := func(what string, n int) string {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = what + " " + strconv.Itoa(i+1)
		}
		return strings.Join(lines, "\r")
	}
	group, pictures := t.PPTPictures(t.PNG(4, 3))
	deck := pptDeck{
		doc: [][]byte{group},
		master: [][]byte{t.PPTShapes(
			t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, paras("Master", 3))}.Bytes(),
			t.PPTShape{Top: 150, Left: 5000, Right: 5600, Bottom: 450, Props: []t.ArtProp{{ID: 0x0104, Value: 1}}}.Bytes(),
		)},
		notesMaster: t.PPTShapes(t.PPTShape{Top: 100, Left: 100, Right: 2000, Bottom: 300, Text: t.PPTText(4, "Course 101")}.Bytes()),
		slides: []pptSlide{{
			outline: t.PPTText(0, "Shown"),
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 3000, Text: t.PPTText(4, paras("Point", 40))}.Bytes(),
			},
			records: [][]byte{t.PPTCommentOn("Ada", "Check this figure", 2004, 3, 9, 14, 30)},
			notes:   t.PPTShapes(t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 900, Placeholder: 12, Text: t.PPTText(2, paras("Say", 30))}.Bytes()),
			layout:  1,
		}, {
			outline: t.PPTText(0, "No notes"),
			shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
				t.PPTShape{Top: 400, Left: 100, Right: 900, Bottom: 3000, Text: t.PPTText(4, paras("Point", 70))}.Bytes(),
			},
		}},
	}
	streams := deck.file().Streams()
	streams["Pictures"] = pictures
	doc := mustExtract(tt, cfbtest.Compound(streams), nil)
	for i, want := range []int{1 + 40 + 3 + 1 + 30 + 1 + 1, 1 + 70 + 3 + 1} {
		blocks := doc.Parts[i].Blocks
		if len(blocks) != want {
			tt.Errorf("slide %d: %d blocks, want %d: %q", i+1, len(blocks), want, slideLines(&doc.Parts[i]))
		}
		if room := cap(blocks) - len(blocks); room > len(blocks)/8+1 {
			tt.Errorf("slide %d: room for %d blocks more than the %d given", i+1, room, len(blocks))
		}
	}
}
