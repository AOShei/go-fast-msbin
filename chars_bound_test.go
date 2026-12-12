package gofastmsbin_test

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// charsTop is where the comments' story of the documents of
// TestCharsPastLastPosition begins: 20 characters before 2^32-1, the
// last character position a Word file can state.
const charsTop uint32 = math.MaxUint32 - 20

// charsComment is the text of their one comment, longer than 20
// characters.
const charsComment = "Read this note past the end of the text."

// piecesPast returns the Clx of a piece table of three pieces: the main
// text, its n characters at fc; a piece from n up to charsTop that lies
// past the end of the stream, which is not read; and the comment's
// story, from charsTop up to 2^32-1, at the bytes after the main text's.
// The characters are two bytes each.
func piecesPast(n int, fc uint32) []byte {
	le := binary.LittleEndian
	cps := []uint32{0, uint32(n), charsTop, math.MaxUint32}
	at := []uint32{fc, 0x3FFFFFFF, fc + 2*uint32(n)}
	var plc []byte
	for _, cp := range cps {
		plc = le.AppendUint32(plc, cp)
	}
	for _, f := range at {
		plc = le.AppendUint16(plc, 0)
		plc = le.AppendUint32(plc, f)
		plc = le.AppendUint16(plc, 0)
	}
	return append(le.AppendUint32([]byte{2}, uint32(len(plc))), plc...)
}

// A malformed document whose file information block gives counts of
// characters for its stories that add up past 2^32-1 places a story
// past the last position a file can state. Location.Chars holds 32 bits,
// as the file's positions are: a comment whose characters run past
// 2^32-1 has its location cut there, never wrapped, and the document
// says so, once, with how many.
func TestCharsPastLastPosition(tt *testing.T) {
	le := binary.LittleEndian
	check := func(tt *testing.T, doc *gofastcore.Document) {
		tt.Helper()
		var found bool
		for _, b := range doc.Parts[0].Blocks {
			if end := int64(b.Loc.Chars) + int64(b.Loc.CharsLength); end > math.MaxUint32 {
				tt.Errorf("%s %q runs past 2^32-1: %+v", b.Kind, b.Text, b.Loc)
			}
			if b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteComment {
				continue
			}
			found = true
			if b.Text == "" || !strings.Contains(charsComment, strings.TrimSpace(b.Text)) {
				tt.Errorf("the comment's text: %q", b.Text)
			}
			if b.Loc.Chars != charsTop || b.Loc.CharsLength != math.MaxUint32-charsTop {
				tt.Errorf("the comment's location: %+v, want %d characters from %d", b.Loc, math.MaxUint32-charsTop, charsTop)
			}
		}
		if !found {
			tt.Fatalf("no comment: %+v", doc.Parts[0].Blocks)
		}
		var repaired []gofastcore.Warning
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputRepaired {
				repaired = append(repaired, w)
			}
		}
		if len(repaired) != 1 || repaired[0].Severity != gofastcore.SeverityWarning ||
			!strings.Contains(repaired[0].Message, "4294967295") || !strings.Contains(repaired[0].Message, ": 1 character location that runs past it ends there") {
			tt.Errorf("want one input.repaired for 1 location: %+v", doc.Warnings)
		}
	}

	tt.Run("Word 97", func(tt *testing.T) {
		main := "A claim\x05."
		streams := t.WordStreams(t.DocFile{
			Styles:   docStyles,
			Main:     []t.DocPara{{Text: main}},
			Comments: []t.DocComment{{Author: "Ada", Text: []t.DocPara{{Text: charsComment}}}},
		})
		word, table := streams["WordDocument"], streams["1Table"]
		ccpText := len(main) + 1
		if got := le.Uint32(word[64+4*3:]); got != uint32(ccpText) {
			tt.Fatalf("ccpText %d", got)
		}
		// ccpFtn and ccpHdd: the comments' story, after them, at charsTop.
		le.PutUint32(word[64+4*4:], math.MaxInt32)
		le.PutUint32(word[64+4*5:], charsTop-uint32(ccpText)-math.MaxInt32)
		// The piece table (fcClx, the 34th pair of FibRgFcLcb), in place
		// of the one written.
		fc := le.Uint32(table[le.Uint32(word[154+8*33:])+5+8+2:]) // the first piece's, of two bytes to a character
		clx := piecesPast(ccpText, fc)
		le.PutUint32(word[154+8*33:], uint32(len(table)))
		le.PutUint32(word[158+8*33:], uint32(len(clx)))
		streams["1Table"] = append(table, clx...)
		check(tt, mustExtract(tt, cfbtest.Compound(streams), nil))
		sameRepaired(tt, cfbtest.Compound(streams))
	})

	tt.Run("Word 6", func(tt *testing.T) {
		text := "Body\x05.\r"
		word := t.Word6Doc{Lid: 0x0409, Text: text, Wide: true,
			Comments: []t.Word6Comment{{At: 4, Text: charsComment}}, Authors: []string{"Ann"}}.Stream()
		ccpText := len(text)
		if got := le.Uint32(word[0x34:]); got != uint32(ccpText) {
			tt.Fatalf("ccpText %d", got)
		}
		// ccpFtn and ccpHdd: the comments' story, after them, at charsTop.
		le.PutUint32(word[0x38:], math.MaxInt32)
		le.PutUint32(word[0x3C:], charsTop-uint32(ccpText)-math.MaxInt32)
		// The piece table (fcClx, at 0x160), in place of the one written.
		clx := piecesPast(ccpText, le.Uint32(word[0x18:]))
		le.PutUint32(word[0x160:], uint32(len(word)))
		le.PutUint32(word[0x164:], uint32(len(clx)))
		word = append(word, clx...)
		check(tt, mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": word}), nil))
		sameRepaired(tt, cfbtest.Compound(map[string][]byte{"WordDocument": word}))
	})
}

// sameRepaired checks that a reader that streams the parts is told what
// a reader of the whole document is in input.repaired.
func sameRepaired(tt *testing.T, data []byte) {
	tt.Helper()
	whole, _ := warning(mustExtract(tt, data, nil).Warnings, gofastcore.WarnInputRepaired)
	streamed, _ := warning(streamedWarnings(tt, data), gofastcore.WarnInputRepaired)
	if whole != streamed {
		tt.Errorf("whole: %+v; streamed: %+v", whole, streamed)
	}
}
