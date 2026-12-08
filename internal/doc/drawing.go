package doc

import (
	"sort"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-msbin/internal/media"
	"github.com/go-fast-docs/go-fast-msbin/internal/officeart"
	"github.com/go-fast-docs/go-fast-msbin/internal/unit"
	"github.com/go-fast-docs/go-fast-msbin/internal/warn"
)

// What a document holds besides the text of its stories: shapes drawn
// over the page, which may hold text (text boxes) or show a picture, and
// pictures in the line of the text ([MS-DOC] 2.9.172, 2.9.253, 2.8.37).

// shape is a shape of the drawing that is anchored in the text.
type shape struct {
	textbox int // the text box it holds, from 0; -1 for none
	blip    int // the picture it shows, from 1 in the store; 0 for none
	hidden  bool
	linked  bool // its picture is linked to a file outside the document
	header  bool // it is of the drawing of the headers and footers
	alt     string
	href    string // where it leads when clicked (pihlShape), as the file gives it
	word    string // the text of a WordArt shape (gtextUNICODE), cleaned
}

// drawing is what the drawing layer of a document says.
type drawing struct {
	shapes map[uint32]*shape
	store  []officeart.StoreEntry
	// boxHidden says which text boxes of the main text are those of
	// hidden shapes, by their number from 0.
	boxHidden map[int]bool
	anchors   []int64  // where shapes are anchored in the main text, in order
	spids     []uint32 // and which shape each is
	boxes     []int64  // where each text box's text begins, in the story of text boxes
	hdrBoxes  []int64  // and each text box of the headers and footers, in theirs
	// linked counts the shapes of the drawings whose pictures are linked
	// to files outside the document, and hdrAnchors says where shapes are
	// anchored in the headers and footers, counted from the start of the
	// text: with the anchors in the main text, it tells which of those
	// shapes stand in the result of an INCLUDEPICTURE field.
	linked     int
	hdrAnchors []int64
	hdrSpids   []uint32
}

// Bounds on the drawing.
const (
	maxShapes   = warn.MaxShapes
	maxPictures = warn.MaxPictures
)

// readDrawing reads the drawing layer: the shapes and the store of
// pictures (in the table stream), where the shapes are anchored, and
// where the text of the text boxes is.
func (d *Doc) readDrawing() *drawing {
	dr := &drawing{shapes: map[uint32]*shape{}}
	f := d.f
	// The drawings: the group, with the store of pictures, and then a
	// drawing for the main text and one for the headers, each after a
	// byte that says which it is: 1 for the headers (OfficeArtWordDrawing,
	// its dgglbl).
	b := f.part(d.table, fcDggInfo)
	if group, rest, ok := officeart.Next(b); ok && group.Type == officeart.DggContainer {
		var past int
		dr.store, past = officeart.Store(group.Body, maxPictures)
		d.lost.Add(warn.CapPictures, int64(past))
		for len(rest) > 1 {
			header := rest[0] == 1
			dg, after, ok := officeart.Next(rest[1:])
			if !ok {
				break
			}
			rest = after
			var cur *shape
			// The groups the shape being read is in: how deep each is,
			// and whether it, or one it is in, is hidden. A hidden group
			// hides the shapes in it.
			type group struct {
				depth  int
				hidden bool
			}
			var groups []group
			own := false          // the shape being read is its group's own
			linked := false       // the shape being read has been counted as linked
			var p officeart.Props // kept from one table of properties to the next
			officeart.Walk(dg.Body, func(r officeart.Rec, depth int) bool {
				if r.Type == officeart.SpgrContainer && depth >= officeart.MaxDepth {
					// A group nested deeper than the walk follows: not read.
					d.lost.Add(warn.CapGroupDepth, 1)
				}
				for len(groups) > 0 && depth <= groups[len(groups)-1].depth {
					groups = groups[:len(groups)-1]
				}
				switch r.Type {
				case officeart.SpgrContainer:
					groups = append(groups, group{depth, len(groups) > 0 && groups[len(groups)-1].hidden})
				case officeart.Sp:
					cur, own, linked = nil, false, false
					if len(r.Body) >= 4 && len(dr.shapes) >= maxShapes {
						d.lost.Add(warn.CapDrawingShapes, 1)
					}
					if len(r.Body) >= 4 && len(dr.shapes) < maxShapes {
						cur = &shape{textbox: -1, header: header}
						dr.shapes[le.Uint32(r.Body)] = cur
						if len(groups) > 0 {
							// The first shape of a group is the group's
							// own, and says so (fGroup).
							own = len(r.Body) >= 8 && le.Uint32(r.Body[4:])&1 != 0
							cur.hidden = groups[len(groups)-1].hidden
						}
					}
				case officeart.OPT, officeart.SecondaryOPT, officeart.TertiaryOPT:
					// Each table of properties by itself.
					p.Reset()
					p.ReadProps(r.Inst, r.Body)
					if p.Linked() && !linked {
						linked = true
						dr.linked++
						if cur != nil {
							cur.linked = true
						}
					}
					if cur == nil {
						break
					}
					// The text a shape holds is named by a number whose
					// high half counts the text boxes from 1.
					if v, ok := p.Value(officeart.PropTextID); ok && v>>16 > 0 {
						cur.textbox = int(v>>16) - 1
					}
					if p.Hidden() && own {
						groups[len(groups)-1].hidden = true
					}
					if v, ok := p.Value(officeart.PropBlip); ok {
						cur.blip = int(v)
					}
					if p.Hidden() {
						cur.hidden = true
					}
					if alt := p.String(officeart.PropDescription); alt != "" {
						cur.alt, _ = clean.String([]byte(alt), clean.Prose)
					}
					if href := p.Hyperlink(); href != "" {
						cur.href = href
					}
					if word := p.String(officeart.PropUnicodeText); word != "" {
						cur.word, _ = clean.String([]byte(word), clean.Prose)
					}
				}
				return true
			})
		}
	}
	// The text boxes of the headers are counted apart from those of the
	// main text: a shape of the headers says nothing of the main text's.
	for _, sh := range dr.shapes {
		if sh.hidden && sh.textbox >= 0 && !sh.header {
			if dr.boxHidden == nil {
				dr.boxHidden = map[int]bool{}
			}
			dr.boxHidden[sh.textbox] = true
		}
	}
	// Where the shapes are anchored: positions in the main text, and for
	// each the shape's number ([MS-DOC] 2.9.253, Spa: 26 bytes).
	cps, data := plc(f.part(d.table, fcPlcSpaMom), 26)
	d.lost.Add(warn.CapDrawingShapes, int64(min(len(cps)-1, len(data)/26)-maxShapes))
	for i := 0; i+1 < len(cps) && 26*i+4 <= len(data) && i < maxShapes; i++ {
		dr.anchors = append(dr.anchors, cps[i])
		dr.spids = append(dr.spids, le.Uint32(data[26*i:]))
	}
	// Where the shapes of the headers and footers are anchored: positions
	// in their story.
	cps, data = plc(f.part(d.table, fcPlcSpaHdr), 26)
	d.lost.Add(warn.CapDrawingShapes, int64(min(len(cps)-1, len(data)/26)-maxShapes))
	for i := 0; i+1 < len(cps) && 26*i+4 <= len(data) && i < maxShapes; i++ {
		dr.hdrAnchors = append(dr.hdrAnchors, d.hddAt+cps[i])
		dr.hdrSpids = append(dr.hdrSpids, le.Uint32(data[26*i:]))
	}
	// The text of the text boxes: positions in their story, and those of
	// the headers and footers in theirs.
	dr.boxes, _ = plc(f.part(d.table, fcPlcftxbxTxt), 22)
	dr.hdrBoxes, _ = plc(f.part(d.table, fcPlcfHdrtxbxTxt), 22)
	return dr
}

// boxStory says where the text of a text box is: from, and up to, in
// the text of the document. header says it is one of the headers and
// footers. ok is false for a box the file does not place.
func (d *Doc) boxStory(box int, header bool) (from, to int64, ok bool) {
	dr := d.drawing
	base, length, boxes := d.ednAt+d.f.ccpEdn, d.f.ccpTxbx, dr.boxes
	if header {
		base, length, boxes = base+d.f.ccpTxbx, d.f.ccpHdrTxbx, dr.hdrBoxes
	}
	if box < 0 || box+1 >= len(boxes) {
		return 0, 0, false
	}
	from, to = base+boxes[box], base+boxes[box+1]
	return from, to, to > from && to <= base+length
}

// anchored returns the blocks of what is anchored in the paragraph whose
// characters are cp0 up to end: the text of text boxes, and pictures.
// The reader of a header or footer (hdr) finds them among the shapes of
// the drawing of the headers, the root among those of the main text.
func (r *reader) anchored(cp0, end int64) []gofastcore.Block {
	dr := r.d.drawing
	if dr == nil {
		return nil
	}
	anchors, spids := dr.anchors, dr.spids
	root := r
	if r.hdr {
		anchors, spids, root = dr.hdrAnchors, dr.hdrSpids, r.root
	}
	done := &root.boxDone
	if r.hdr {
		done = &root.hdrBoxDone
	}
	var out []gofastcore.Block
	from := sort.Search(len(anchors), func(i int) bool { return anchors[i] >= cp0 })
	for i := from; i < len(anchors) && anchors[i] <= end; i++ {
		sh := dr.shapes[spids[i]]
		if sh == nil {
			continue
		}
		var blocks []gofastcore.Block
		// A shape's text box is one of its drawing's.
		if sh.textbox >= 0 && sh.header == r.hdr && !(*done)[sh.textbox] {
			if lo, hi, ok := r.d.boxStory(sh.textbox, r.hdr); ok {
				if *done == nil {
					*done = map[int]bool{}
				}
				(*done)[sh.textbox] = true
				c := r.child()
				blocks = c.story(lo, hi)
				r.merge(c)
			}
		}
		if sh.blip > 0 {
			if b, ok := r.picture(sh.blip, sh.alt, sh.href); ok {
				blocks = append(blocks, b)
			}
		}
		if sh.word != "" {
			// A WordArt shape draws its text as a picture of letters (a
			// watermark is one, in a header): the text is the shape's,
			// a paragraph each line, as the readers of workbooks and
			// presentations give it and go-fast-ooxml and go-fast-rtf
			// give theirs.
			for _, line := range strings.Split(sh.word, "\n") {
				if line = strings.TrimSpace(line); line == "" {
					continue
				}
				if !r.room.Take(gofastcore.BlockCost + len(line)) {
					r.cut = true
					break
				}
				blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: line})
			}
		}
		hidden := sh.hidden
		for _, run := range r.hid {
			// A shape anchored in hidden text is hidden with it.
			hidden = hidden || run[0] <= anchors[i] && anchors[i] < run[1]
		}
		if hidden {
			// The shape is hidden, and so all of each block in it: the
			// reason is the block's, and no longer that of a part of it.
			for k := range blocks {
				blocks[k].SetDisplayWhole(gofastcore.DisplayHidden)
			}
		}
		out = append(out, blocks...)
	}
	return out
}

// picture makes the image block of a picture of the store; href is
// where the shape that shows it leads, if it is a link.
func (r *reader) picture(number int, alt, href string) (gofastcore.Block, bool) {
	mode := gofastcore.ImagesMeta
	if r.d.opts != nil {
		mode = r.d.opts.Images
	}
	if mode == gofastcore.ImagesNone {
		r.note("sawImage")
		return gofastcore.Block{}, false
	}
	dr := r.d.drawing
	var blip officeart.Rec
	if number <= len(dr.store) {
		e := dr.store[number-1]
		blip = e.Blip
		// A picture the store does not hold is in the WordDocument
		// stream, at the place its entry gives.
		if blip.Type == 0 && e.Size > 0 && int64(e.Offset)+8 <= int64(len(r.d.stream)) {
			if rec, _, ok := officeart.Next(r.d.stream[e.Offset:]); ok {
				blip = rec
			}
		}
	}
	return r.image("image"+strconv.Itoa(number), blip, alt, href, mode)
}

// image makes an image block of a picture record. href is where the
// picture leads, if it is a link (unit.ImageHref says whether it is
// given).
func (r *reader) image(id string, blip officeart.Rec, alt, href string, mode gofastcore.ImageMode) (gofastcore.Block, bool) {
	if !unit.ImageHref(r.d.opts) {
		href = ""
	} else {
		href = r.lost.Address(href)
	}
	if !r.room.Take(gofastcore.BlockCost + len(alt) + len(href)) {
		r.cut = true
		return gofastcore.Block{}, false
	}
	img, err := media.Image(0, blip, mode, gofastcore.DecodeBudgetFrom(r.ctx))
	if err != nil {
		r.note("budget")
	}
	// The picture's name: its number in the store, or where it is in the
	// Data stream, and the extension of its type.
	ext := ""
	if i := len("image0"); len(img.ID) > i {
		ext = img.ID[i:]
	}
	img.ID = id + ext
	img.Href = href
	return gofastcore.Block{Kind: gofastcore.KindImage, Text: alt, Image: img}, true
}

// inline makes the image block of a picture in the line of the text,
// which is in the Data stream at the given place ([MS-DOC] 2.9.191,
// PICFAndOfficeArtData: a length, the length of a header, the header,
// and then a shape and the picture it shows). A picture linked to a file
// outside the document is counted, unless it is the result of an
// INCLUDEPICTURE field (include), which is counted instead. href is where
// the link the picture stands in leads (a HYPERLINK field's result), if
// it stands in one; otherwise the picture's own hyperlink is taken.
func (r *reader) inline(at uint32, include bool, href string) (gofastcore.Block, bool) {
	data := r.d.dataStream()
	if int64(at)+6 > int64(len(data)) {
		return gofastcore.Block{}, false
	}
	size, header := int64(le.Uint32(data[at:])), int64(le.Uint16(data[at+4:]))
	end := min(int64(at)+size, int64(len(data)))
	start := int64(at) + header
	if header < 6 || start >= end {
		return gofastcore.Block{}, false
	}
	mode := gofastcore.ImagesMeta
	if r.d.opts != nil {
		mode = r.d.opts.Images
	}
	var blip officeart.Rec
	alt := ""
	var props officeart.Props
	officeart.Walk(data[start:end], func(rec officeart.Rec, depth int) bool {
		switch {
		case rec.Type == officeart.OPT || rec.Type == officeart.SecondaryOPT || rec.Type == officeart.TertiaryOPT:
			props.ReadProps(rec.Inst, rec.Body)
		case rec.Type == officeart.BSE:
			// An entry of the store around the picture.
			if len(rec.Body) >= 36 {
				if name := int(rec.Body[33]); 36+name <= len(rec.Body) {
					if inner, _, ok := officeart.Next(rec.Body[36+name:]); ok {
						blip = inner
					}
				}
			}
			return false
		case rec.Type >= 0xF018 && rec.Type <= 0xF117 && !rec.Container():
			blip = rec
		}
		return true
	})
	if props.HorizRule() && r.inBody() {
		// Word's horizontal line: a thematic break in the body, as
		// go-fast-ooxml and go-fast-rtf give it, not the picture of a
		// line (most have none). Elsewhere (a table, a header, a note) it
		// is a picture as before, as there.
		if !r.room.Take(gofastcore.BlockCost) {
			r.cut = true
			return gofastcore.Block{}, false
		}
		return gofastcore.Block{Kind: gofastcore.KindThematicBreak, Origin: gofastcore.OriginNative}, true
	}
	if props.Linked() && !include {
		r.external++
	}
	if blip.Type == 0 {
		return gofastcore.Block{}, false // a picture kept elsewhere, or an object's stand-in with none
	}
	if mode == gofastcore.ImagesNone {
		r.note("sawImage")
		return gofastcore.Block{}, false
	}
	alt, _ = clean.String([]byte(props.String(officeart.PropDescription)), clean.Prose)
	if href == "" {
		href = props.Hyperlink()
	}
	b, ok := r.image("image-d"+strconv.FormatUint(uint64(at), 10), blip, alt, href, mode)
	if ok && props.Hidden() {
		b.SetDisplayWhole(gofastcore.DisplayHidden)
	}
	return b, ok
}

// note records something a reading found out, at its root.
func (r *reader) note(what string) {
	root := r
	if r.root != nil {
		root = r.root
	}
	switch what {
	case "sawImage":
		root.sawImage = true
	case "budget":
		root.budget = true
	}
}
