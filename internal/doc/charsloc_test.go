package doc

import (
	"math"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A location that runs past 2^32-1 is cut there, and one that begins
// past it is not given; none is wrapped. charsCutIn counts those cut
// that are given, in blocks and in the rows of their tables.
func TestCharsLoc(t *testing.T) {
	const top = math.MaxUint32
	for _, c := range []struct {
		cp, n int64
		want  gofastcore.Location
		cut   bool
	}{
		{0, 0, gofastcore.Location{}, false},
		{5, 10, gofastcore.Location{Chars: 5, CharsLength: 10}, false},
		{top - 10, 10, gofastcore.Location{Chars: top - 10, CharsLength: 10}, false},
		{top - 10, 11, gofastcore.Location{Chars: top - 10, CharsLength: 10}, true},
		{top - 10, 1 << 33, gofastcore.Location{Chars: top - 10, CharsLength: 10}, true},
		{top, 1, gofastcore.Location{}, true},
		{1 << 32, 1, gofastcore.Location{}, true},
		{5 << 32, 1 << 31, gofastcore.Location{}, true},
	} {
		if got, cut := charsLoc(c.cp, c.n); got != c.want || cut != c.cut {
			t.Errorf("charsLoc(%d, %d) = %+v, %v; want %+v, %v", c.cp, c.n, got, cut, c.want, c.cut)
		}
	}
	cut, _ := charsLoc(top-3, 7)
	blocks := []gofastcore.Block{
		{Loc: cut},
		{Loc: gofastcore.Location{Chars: 1, CharsLength: 2}},
		{Table: &gofastcore.Table{RowLocs: []gofastcore.Location{cut, {Chars: 4, CharsLength: 1}, cut}}},
		{},
	}
	if n := charsCutIn(blocks); n != 3 {
		t.Errorf("charsCutIn: %d, want 3", n)
	}
}
