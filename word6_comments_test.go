package gofastmsbin_test

import (
	"encoding/binary"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	t "github.com/go-fast-docs/go-fast-msbin/internal/msbintest"
)

// A Word 6/95 document whose comments' references give no comment, and
// whose comments' story is its last mark alone, as Word writes a
// document with no comments (ccpAtn 1, a PlcfandRef of one position),
// has no comment to count. Where that story has text, the text is
// counted as one comment not read, as before.
func TestWord6CommentStoryMarkOnly(tt *testing.T) {
	unread := func(comment string) string {
		d := t.Word6Doc{Lid: 0x0409, Text: "Body.\r", Comments: []t.Word6Comment{{At: 0, Author: 0, Text: comment}}, Authors: []string{"A"}}
		s := d.Stream()
		// The references: the last position alone, no comment.
		binary.LittleEndian.PutUint32(s[0x7C:], 4)
		doc := mustExtract(tt, cfbtest.Compound(map[string][]byte{"WordDocument": s}), nil)
		if len(doc.Parts) != 1 || len(doc.Parts[0].Blocks) != 1 || doc.Parts[0].Blocks[0].Text != "Body." {
			tt.Errorf("%q: %+v", comment, doc.Parts)
		}
		w, _ := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
		return w.Message
	}
	if got := unread(""); got != "" {
		tt.Errorf("mark alone: %q", got)
	}
	if got := unread("Check this."); got != "1 comment (Word 6/95)" {
		tt.Errorf("text: %q", got)
	}
}
