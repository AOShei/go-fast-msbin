// Package warn holds what the readers share in saying what a fixed bound
// left out, and the messages of warnings several of them raise. The
// codes are go-fast-core's: this library has none of its own.
package warn

import (
	"errors"
	"strconv"

	"github.com/go-fast-docs/go-fast-core"
)

// ErrText is what a reader ends with when the document has taken all the
// text it may hold (gofastcore.Limits.MaxTextBytes).
var ErrText = errors.New(TextLimit)

// TextLimit says the text budget ran out, worded by go-fast-core as in
// every library; what it cut follows it in a message of its own.
var TextLimit = gofastcore.TextLimitMessage("")

// TextCut is the message of the limit.exceeded warning on a part cut off
// for that reason; what stands for "part" is the kind of part.
func TextCut(noun string) string {
	return gofastcore.TextLimitMessage("the " + noun + " is cut off there")
}

// Unmapped is the message of gofastcore.WarnTextUnmappedGlyphs: n codes of
// a symbol font that have no character in Unicode.
func Unmapped(n int) string {
	return strconv.Itoa(n) + " characters of a symbol font that have no character in Unicode appear as U+FFFD"
}

// FitRows returns how many of rows rows of cols cells a table block can
// have and stay within what budget has left, taking
// gofastcore.BlockCost for the block and gofastcore.CellCost for each
// cell (the cells' text was taken as it was read), and takes it. A result
// below rows means the table is cut there; 0 means not even its block
// fits, and nothing is taken.
func FitRows(budget *gofastcore.TextBudget, rows, cols int) int {
	if cols <= 0 || rows <= 0 {
		return rows
	}
	if budget == nil {
		return rows
	}
	left := budget.Left() - gofastcore.BlockCost
	if left < int64(gofastcore.CellCost*cols) {
		return 0
	}
	fit := min(int64(rows), left/int64(gofastcore.CellCost*cols))
	budget.Take(gofastcore.BlockCost + gofastcore.CellCost*int(fit)*cols)
	return int(fit)
}

// UnmappedEquation is the message of gofastcore.WarnTextUnmappedGlyphs
// for n characters of equations that Unicode has no character for.
func UnmappedEquation(n int) string {
	return strconv.Itoa(n) + " characters of equations that Unicode has no character for are U+FFFD"
}
