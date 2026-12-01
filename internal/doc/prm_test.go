package doc

import (
	"bytes"
	"testing"
)

// A piece's single change (a Prm0) is made into a change of the usual
// form: the full code of the change its number names, and its operand.
// Number 0 with operand 0 is no change, and a number the table does not
// name is none.
func TestPrm0(tt *testing.T) {
	r := &reader{d: &Doc{}}
	prm0 := func(isprm, val byte) uint16 { return uint16(isprm)<<1 | uint16(val)<<8 }
	for _, c := range []struct {
		prm  uint16
		want []byte
	}{
		{prm0(0, 0), nil},
		{prm0(0, 3), []byte{0x79, 0x28, 3}},          // sprmCLbcCRJ
		{prm0(0x01, 1), nil},                         // not in the table
		{prm0(0x56, 0x81), []byte{0x36, 0x08, 0x81}}, // sprmCFItalic
		{prm0(0x5C, 1), []byte{0x3C, 0x08, 1}},       // sprmCFVanish
		{prm0(0x41, 1), []byte{0x00, 0x08, 1}},       // sprmCFRMarkDel
		{prm0(0x7E, 1), []byte{0x43, 0x24, 1}},       // sprmPFNumRMIns
		{prm0(0x7F, 1), nil},                         // not in the table
		{prm0(0x78, 2), []byte{0x40, 0x26, 2}},       // sprmPOutLvl
		{prm0(0x0C, 4), []byte{0x0A, 0x26, 4}},       // sprmPIlvl
	} {
		if got := r.modifier(c.prm); !bytes.Equal(got, c.want) {
			tt.Errorf("prm %#04x: % x, want % x", c.prm, got, c.want)
		}
	}
	// Each change the table names takes an operand of one byte.
	for isprm, op := range prm0Sprms {
		if op != 0 && op>>13 > 1 {
			tt.Errorf("isprm %#02x: %#04x takes more than a byte", isprm, op)
		}
	}
}
