package gofastmsbin_test

import (
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/cfb/cfbtest"
	t "github.com/AOShei/go-fast-msbin/internal/msbintest"
)

// imageHrefs gives the image blocks of a part in a line each: the text
// (its description) and where the image leads, if anywhere.
func imageHrefs(part *gofastcore.Part) []string {
	var out []string
	for _, b := range part.Blocks {
		if b.Image != nil {
			out = append(out, b.Text+" -> "+b.Image.Href)
		}
	}
	return out
}

// A picture on a slide that a click follows a link from is a link
// (Image.Href), at the address its text would be given, whether or not
// links are asked for in spans: a click that opens a file or starts a program is active
// content and gives none, nor does what the mouse passing over it does,
// nor a jump to a slide of the presentation. A picture of the master is a
// link on every slide that shows it.
func TestPresentationPictureLinks(tt *testing.T) {
	group, pictures := t.PPTPictures(t.PNG(4, 3))
	picture := func(left int16, alt string, data []byte, props ...t.ArtProp) []byte {
		props = append(props, t.ArtProp{ID: 0x0104, Value: 1}, t.ArtProp{ID: 0x0381, Text: alt})
		return t.PPTShape{Top: 1000, Left: left, Right: left + 500, Bottom: 1400, Props: props, Data: data}.Bytes()
	}
	hover := t.PPTContainer(t.PPTInteractive, 1, t.PPTAtom(0x0FF3, 0, t.Cat(t.U32(0, 7), []byte{4, 0, 0, 0, 0x08, 0, 0, 0})...))
	deck := pptDeck{
		doc: [][]byte{group, t.PPTContainer(t.PPTExObjList, 0,
			t.PPTHyperlink(7, "https://example.com/"), t.PPTHyperlink(8, `C:\files\report.pdf`),
			t.PPTHyperlink(9, "Slide 2"), t.PPTHyperlink(10, "https://example.com/logo"), t.PPTHyperlink(11, "other.ppt"))},
		master: [][]byte{t.PPTShapes(picture(5000, "logo", t.PPTClick(10, 4, 0x08)))},
		slides: []pptSlide{
			{outline: t.PPTText(0, "One"), shapes: [][]byte{
				t.PPTShape{Top: 100, Left: 100, Right: 900, Bottom: 300, Placeholder: 13, OutlineRef: 1}.Bytes(),
				picture(100, "address", t.PPTClick(7, 4, 0x08)),
				picture(700, "file", t.PPTClick(8, 4, 0x0A)),
				picture(1300, "hover", hover),
				picture(1900, "slide", t.PPTClick(9, 4, 0x07)),
				picture(2500, "own", nil, t.ArtProp{ID: 0x0382, Bytes: t.Hyperlink("https://example.com/own", "")}),
				picture(3100, "plain", nil),
				picture(3700, "presentation", t.PPTClick(11, 4, 0x09)),
			}},
		},
	}
	streams := deck.file().Streams()
	streams["Pictures"] = pictures
	data := cfbtest.Compound(streams)
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	got := strings.Join(imageHrefs(&doc.Parts[0]), "\n")
	want := strings.Join([]string{
		"address -> https://example.com/", "file -> ", "hover -> ", "slide -> ",
		"own -> https://example.com/own", "plain -> ", "presentation -> ", "logo -> https://example.com/logo",
	}, "\n")
	if got != want {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || !strings.HasPrefix(w.Message, "2 ") {
		tt.Errorf("active content: %+v", doc.Warnings)
	}
	// Markdown writes the link around the picture.
	if md := doc.Markdown(); !strings.Contains(md, "[![address](image1.png)](<https://example.com/>)") {
		tt.Errorf("markdown:\n%s", md)
	}
	// Without links in spans, the same: Image.Href is the image's, not a
	// span (unit.ImageHref).
	doc = mustExtract(tt, data, nil)
	if got := strings.Join(imageHrefs(&doc.Parts[0]), "\n"); got != want {
		tt.Errorf("without Spans: got\n%s\nwant\n%s", got, want)
	}
}

// A picture in the line of a Word document's text that stands in the
// result of a HYPERLINK field is a link to where the field leads; a shape
// drawn over the page with a hyperlink of its own (pihlShape) is a link
// to its target. Others are not links.
func TestWordPictureLinks(tt *testing.T) {
	linked, plain, own := wordInlinePicture("in a link"), wordInlinePicture("plain"), wordInlinePicture("own link")
	// The third picture's shape has a hyperlink of its own.
	ownShape := t.ArtContainer(0xF004,
		t.ArtProps(t.ArtProp{ID: 0x0381, Text: "own link"}, t.ArtProp{ID: 0x0382, Bytes: t.Hyperlink("", "chapter2")}),
		t.Art(0, 0x6E0, 0xF01E, t.Cat(make([]byte, 16), []byte{0xFF}, t.PNG(4, 3))...))
	own = t.Cat(t.U32(uint32(68+len(ownShape))), t.U16(68), make([]byte, 62), ownShape)
	at := []int{0, len(linked), len(linked) + len(plain)}
	field := "\x13 HYPERLINK \"https://example.com/page\" \x14\x01\x15 and \x01 and \x01 and \x08."
	pic := func(n int) t.DocRun { return t.DocRun{Len: 1, Chpx: wordPictureAt(n)} }
	runs := []t.DocRun{
		{Len: strings.IndexByte(field, 0x01)}, pic(at[0]), {Len: 6}, pic(at[1]), {Len: 5}, pic(at[2]), {Len: 5},
		{Len: 1, Chpx: t.Sprm(0x0855, 1)}, {Len: 1},
	}
	png := t.Art(0, 0x6E0, 0xF01E, t.Cat(make([]byte, 16), []byte{0xFF}, t.PNG(4, 3))...)
	entry := t.Art(2, 6, 0xF007, t.Cat([]byte{6, 6}, make([]byte, 16), t.U16(0xFF), t.U32(uint32(len(png))), t.U32(1), t.U32(0), []byte{0, 0, 0, 0}, png)...)
	group := t.ArtContainer(0xF000, t.Art(0, 0, 0xF006, make([]byte, 16)...), t.ArtContainer(0xF001, entry))
	drawing := t.ArtContainer(0xF002, t.ArtContainer(0xF003, wordShape(1, true),
		wordShape(10, false, t.ArtProp{ID: 0x0104, Value: 1}, t.ArtProp{ID: 0x0381, Text: "floating"},
			t.ArtProp{ID: 0x0382, Bytes: t.Hyperlink("https://example.com/float", "")})))
	streams := t.WordStreams(t.DocFile{
		Styles:  docStyles,
		Main:    []t.DocPara{{Text: field, Runs: runs}},
		Drawing: t.Cat(group, []byte{0}, drawing),
		Anchors: []t.DocAnchor{{CP: strings.IndexByte(field, 0x08), Shape: 10}},
	})
	streams["Data"] = t.Cat(linked, plain, own)
	data := cfbtest.Compound(streams)
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	got := strings.Join(imageHrefs(&doc.Parts[0]), "\n")
	want := strings.Join([]string{
		"in a link -> https://example.com/page", "plain -> ", "own link -> #chapter2",
		"floating -> https://example.com/float",
	}, "\n")
	if got != want {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// Without links in spans, the same: Image.Href is the image's, not a
	// span (unit.ImageHref).
	doc = mustExtract(tt, data, nil)
	if got := strings.Join(imageHrefs(&doc.Parts[0]), "\n"); got != want {
		tt.Errorf("without Spans: got\n%s\nwant\n%s", got, want)
	}
}

// A picture on a sheet with a hyperlink of its own (pihlShape) is a link
// to its target: an address, or a place in the workbook.
func TestWorkbookPictureLinks(tt *testing.T) {
	links := [][]byte{t.DrawingGroup(t.PNG(3, 2))}
	blip := t.ArtProp{ID: 0x0104, Value: 1}
	sheet := [][]byte{
		t.Label(0, 0, xfGeneral, "x"),
		t.MsoDrawing(t.ArtShape(1, 2, 2, blip, t.ArtProp{ID: 0x0381, Text: "site"},
			t.ArtProp{ID: 0x0382, Bytes: t.Hyperlink("https://example.com/", "")})), t.Obj(8, 1),
		t.MsoDrawing(t.ArtShape(2, 4, 2, blip, t.ArtProp{ID: 0x0381, Text: "place"},
			t.ArtProp{ID: 0x0382, Bytes: t.Hyperlink("", "Data!A1")})), t.Obj(8, 2),
		t.MsoDrawing(t.ArtShape(3, 6, 2, blip, t.ArtProp{ID: 0x0381, Text: "plain"})), t.Obj(8, 3),
	}
	data := book(links, t.Sheet{Name: "Data", Records: sheet})
	doc := mustExtract(tt, data, &gofastcore.Options{Spans: true})
	got := strings.Join(imageHrefs(&doc.Parts[0]), "\n")
	want := "site -> https://example.com/\nplace -> #Data!A1\nplain -> "
	if got != want {
		tt.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// Without links in spans, the same: Image.Href is the image's, not a
	// span (unit.ImageHref).
	doc = mustExtract(tt, data, nil)
	if got := strings.Join(imageHrefs(&doc.Parts[0]), "\n"); got != want {
		tt.Errorf("without Spans: got\n%s\nwant\n%s", got, want)
	}
}
