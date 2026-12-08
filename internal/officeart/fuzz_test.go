package officeart

import (
	"testing"

	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// FuzzRecords reads any drawing: every record and its properties, the
// store of pictures, and the pictures. A record's body lies within what
// holds it, and no picture expands past the limit.
func FuzzRecords(f *testing.F) {
	shape := t.ArtShape(2, 5, 5, t.ArtProp{ID: PropBlip, Value: 1}, t.ArtProp{ID: PropDescription, Text: "alt"},
		t.ArtProp{ID: PropBlipName, Text: `C:\pictures\a.png`}, t.ArtProp{ID: PropBlipFlags, Value: 0x9}, t.ArtProp{ID: PropGroupBools, Value: 0x00020002})
	f.Add(t.DrawingGroup(t.PNG(3, 2))[4:])
	f.Add(shape)
	f.Add(t.ArtContainer(DgContainer, t.ArtContainer(SpgrContainer, shape, t.ArtShape(3, 1, 1, t.ArtProp{ID: PropUnicodeText, Text: "words"}))))
	group, pictures := t.PPTPictures(t.PNG(4, 3))
	f.Add(t.Cat(group[8:], pictures))
	// A shape with a hyperlink of its own (pihlShape).
	f.Add(t.ArtShape(4, 1, 1, t.ArtProp{ID: PropHyperlink, Bytes: t.Hyperlink("https://example.com/", "place")}))
	// A metafile kept compressed, and one that says it is not.
	f.Add(t.Art(0, 0x3D4, blipEMF, t.Cat(make([]byte, 16), make([]byte, 32), []byte{0, 0xFE}, []byte{0x78, 0x9C, 3, 0, 0, 0, 0, 1})...))
	f.Add(t.Art(0, 0x216, blipWMF, t.Cat(make([]byte, 16), make([]byte, 32), []byte{0xFE, 0xFE}, []byte("not compressed"))...))
	f.Add(t.Art(0, 0x7A8, blipDIB, t.Cat(make([]byte, 17), t.U32(40, 2, 2), t.U16(1, 8), t.U32(0, 0, 0, 0, 0, 0))...))
	f.Fuzz(func(tt *testing.T, b []byte) {
		const limit = 1 << 20
		var p Props
		Walk(b, func(r Rec, depth int) bool {
			if len(r.Body) > len(b) || depth > MaxDepth {
				tt.Fatalf("a record of %d bytes at depth %d in %d bytes", len(r.Body), depth, len(b))
			}
			switch {
			case r.Type == OPT || r.Type == SecondaryOPT || r.Type == TertiaryOPT:
				p.Reset()
				p.ReadProps(r.Inst, r.Body)
				p.Value(PropBlip)
				_ = p.String(PropDescription)
				_ = p.String(PropBlipName)
				p.Hidden()
				p.Linked()
				p.Hyperlink()
			case r.Type >= blipFirst && r.Type <= blipLast && !r.Container():
				pic, err := Blip(r, true, limit)
				if int64(len(pic.Data)) > limit && pic.Compressed {
					tt.Fatalf("a picture expanded to %d bytes past a limit of %d (%v)", len(pic.Data), limit, err)
				}
			}
			return true
		})
		// A hyperlink object read from anywhere ends, with any target.
		_ = HyperlinkTarget(b)
		entries, past := Store(b, 16)
		if len(entries) > 16 || past < 0 {
			tt.Fatalf("%d entries and %d past a limit of 16", len(entries), past)
		}
		for _, e := range entries {
			if e.Blip.Type != 0 {
				Blip(e.Blip, false, limit)
			}
		}
	})
}
