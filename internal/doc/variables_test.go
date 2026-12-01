package doc

import (
	"encoding/binary"
	"strconv"
	"testing"
	"unicode/utf16"
)

// Document variables past the bound are counted, and the values of those
// kept are still their own: the names past the bound are passed over to
// come to the values, which follow all the names.
func TestVariablesPastTheBound(tt *testing.T) {
	n := maxVariables + 2
	str := func(s string) []byte {
		u := utf16.Encode([]rune(s))
		b := binary.LittleEndian.AppendUint16(nil, uint16(len(u)))
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		return b
	}
	b := []byte{0xFF, 0xFF}
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	b = binary.LittleEndian.AppendUint16(b, 0) // no extra data
	for i := 0; i < n; i++ {
		b = append(b, str("name"+strconv.Itoa(i))...)
	}
	for i := 0; i < n; i++ {
		b = append(b, str("value"+strconv.Itoa(i))...)
	}
	vars, past := readVariables(b)
	if len(vars) != maxVariables || past != 2 {
		tt.Fatalf("%d variables, %d past", len(vars), past)
	}
	if vars[0].name != "name0" || vars[0].value != "value0" || vars[maxVariables-1].value != "value"+strconv.Itoa(maxVariables-1) {
		tt.Errorf("first %+v, last %+v", vars[0], vars[maxVariables-1])
	}
}
