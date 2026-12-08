package gofastmsbin_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A comment of a Word document saved by Word 2002 or later says when it
// was made (the DTTM of its ATRDPost10, in AtrdExtra), as go-fast-ooxml
// gives w:date; an older file says nothing of it.
func TestWordCommentDates(tt *testing.T) {
	dttm := func(y, mo, d, h, mi int) uint32 {
		return uint32(mi | h<<6 | d<<11 | mo<<16 | (y-1900)<<20)
	}
	file := func(dates bool) *gofastcore.Document {
		return mustExtract(tt, wordFileOf(t.DocFile{
			Main: []t.DocPara{{Text: "A claim\x05 and another\x05."}},
			Comments: []t.DocComment{
				{Author: "Ada", Date: dttm(2003, 4, 5, 6, 7), Text: []t.DocPara{{Text: "\x05 Check this."}}},
				{Author: "Bob", Date: dttm(2004, 12, 31, 23, 59), Text: []t.DocPara{{Text: "\x05 Agreed."}}},
			},
			CommentDates: dates,
		}), nil)
	}
	var got []string
	for _, b := range file(true).Parts[0].Blocks {
		if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteComment {
			got = append(got, b.Attrs[gofastcore.AttrAuthor]+" "+b.Attrs[gofastcore.AttrDate]+" "+b.Text)
		}
	}
	wantLines(tt, "comments", got, []string{"Ada 2003-04-05T06:07:00 Check this.", "Bob 2004-12-31T23:59:00 Agreed."})
	for _, b := range file(false).Parts[0].Blocks {
		if _, ok := b.Attrs[gofastcore.AttrDate]; ok {
			tt.Errorf("a date without AtrdExtra: %+v", b)
		}
	}
}
