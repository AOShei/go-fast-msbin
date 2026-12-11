package gofastmsbin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb"
	gofastmsbin "github.com/go-fast-docs/go-fast-msbin"
	"github.com/go-fast-docs/go-fast-msbin/internal/doc"
)

// The characters a .doc block's place names (Location.Chars) hold the
// block's words, in order, over the corpus's development Word 97-2003
// files: read straight from the document's text (doc.TextAt), apart from
// the reading that made the block, as Word shows it (a field's code left
// out but in a field's own note).
func TestDocCharsCorpus(t *testing.T) {
	raw, err := os.ReadFile("testdata/corpus-dev.json")
	if err != nil {
		t.Skip("no corpus manifest")
	}
	var entries []struct{ Format, Set, Path string }
	json.Unmarshal(raw, &entries)
	var blocks, placed, found int
	missKinds := map[string]int{}
	for _, e := range entries {
		if e.Format != "doc" || e.Set != "dev" {
			continue
		}
		data, err := os.ReadFile("testdata/" + e.Path)
		if err != nil {
			continue
		}
		f, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			continue
		}
		read := func(name string) []byte {
			s, err := f.Open(name)
			if err != nil {
				return nil
			}
			b := make([]byte, s.Size())
			s.ReadAt(b, 0)
			return b
		}
		word := read("WordDocument")
		if len(word) < 4 || word[2] < 0xC1 && word[3] == 0 { // Word 6/95: read by another reader
			continue
		}
		d, err := doc.OpenStreams(word, read, nil, doc.Config{})
		if err != nil {
			continue
		}
		out, err := gofastmsbin.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			continue
		}
		for _, p := range out.Parts {
			for _, b := range p.Blocks {
				blocks++
				if b.Loc.CharsLength == 0 || b.Kind == gofastcore.KindImage {
					continue
				}
				placed++
				text := b.Text
				if b.Table != nil {
					var all []string
					for _, row := range b.Table.Rows {
						all = append(all, row...)
					}
					text = strings.Join(all, " ")
				}
				var words []string
				for _, w := range strings.Fields(text) {
					if w = alnum(w); w != "" {
						words = append(words, w)
					}
				}
				i := 0
				at := d.TextAt(int64(b.Loc.Chars), int64(b.Loc.CharsLength))
				if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredFieldCode {
					at = strings.Map(func(c rune) rune {
						if c < 0x20 {
							return ' '
						}
						return c
					}, at) // a field's code is the note's text
				} else {
					at = shown(at)
				}
				for _, w := range strings.Fields(at) {
					if w = alnum(w); i < len(words) && w != "" && strings.Contains(w, words[i]) {
						i++
					}
				}
				if i == len(words) {
					found++
				} else {
					k := fmt.Sprint(b.Kind) + "/" + b.Attrs[gofastcore.AttrNoteType]
					missKinds[k]++
					if missKinds[k] <= 2 && (b.Kind == gofastcore.KindParagraph || b.Kind == gofastcore.KindNote || b.Kind == gofastcore.KindHeader) {
						t.Logf("%s: %s %q at %d+%d: word %d %q not in %q", e.Path, k, b.Text[:min(len(b.Text), 80)], b.Loc.Chars, b.Loc.CharsLength, i, words[i], at[:min(len(at), 160)])
					}
				}
				if false {
				}
			}
		}
	}
	t.Logf("%d blocks, %d placed, %d of them hold their words; the others by kind: %v", blocks, placed, found, missKinds)
	// Text that is not stored as characters where it stands is not found
	// there, rightly: the entries of a drop-down field (its data), a list's
	// computed labels, a symbol font's characters, WordArt (the shape's
	// properties, placed at the paragraph it is anchored in), equations;
	// and cells merged down a table give their text in another order.
	if placed > 0 && found < placed*98/100 {
		t.Errorf("only %d of %d placed blocks hold their words", found, placed)
	}
}

// shown is a .doc's text as Word shows it, for comparing words: a field's
// code left out (from its begin mark to its separator), its marks and the
// other control characters as spaces.
func shown(s string) string {
	var b strings.Builder
	depth := 0
	inCode := []bool{}
	for _, c := range s {
		switch {
		case c == 0x13:
			depth++
			inCode = append(inCode, true)
		case c == 0x14 && depth > 0:
			inCode[depth-1] = false
		case c == 0x15 && depth > 0:
			depth--
			inCode = inCode[:depth]
		case c == 0x01 || c == 0x08 || c == 0x1F:
			// A picture's or a drawing's mark, an optional hyphen: no text.
		case c == 0x1E:
			b.WriteRune('\u2011') // a non-breaking hyphen, as the block has it
		case depth > 0 && inCode[depth-1]:
		case c < 0x20:
			b.WriteByte(' ')
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// alnum keeps a word's letters and digits: a symbol font's character is
// mapped in the block and stored as another in the text.
func alnum(w string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			return c
		}
		return -1
	}, w)
}
