package doc

import (
	"unicode/utf16"
)

// maxChoices bounds the entries of a drop-down form field read (Word
// allows 25).
const maxChoices = 1024

// formField is what a form field's data says ([MS-DOC] 2.9.78 FFData,
// in the binary data of a NilPICFAndBinData of the Data stream, 2.9.158):
// its kind (0 a text box, 1 a check box, 2 a drop-down list), its name,
// and the entries of a drop-down list.
type formField struct {
	kind    int
	name    string
	entries []string
}

// readFormField reads the form field data at the given place of the Data
// stream; ok is false where it is not there or breaks off.
func readFormField(data []byte, at uint32) (ff formField, ok bool) {
	if int64(at)+6 > int64(len(data)) {
		return ff, false
	}
	lcb, header := int64(int32(le.Uint32(data[at:]))), int64(le.Uint16(data[at+4:]))
	end := min(int64(at)+lcb, int64(len(data)))
	if header < 6 || int64(at)+header > end {
		return ff, false
	}
	b := data[int64(at)+header : end]
	if len(b) < 10 || le.Uint32(b) != 0xFFFFFFFF {
		return ff, false
	}
	ff.kind = int(le.Uint16(b[4:]) & 3)
	b = b[10:] // version, bits, cch, hps
	// An Xstz: a count of characters, the characters, and a null.
	xstz := func() (string, bool) {
		if len(b) < 2 {
			return "", false
		}
		n := int(le.Uint16(b))
		if 2+2*n+2 > len(b) {
			return "", false
		}
		s := wideUnits(b[2 : 2+2*n])
		b = b[2+2*n+2:]
		return s, true
	}
	var name string
	if name, ok = xstz(); !ok {
		return ff, false
	}
	ff.name = name
	if ff.kind == 0 {
		if _, ok = xstz(); !ok { // the default text
			return ff, false
		}
	} else {
		if len(b) < 2 {
			return ff, false
		}
		b = b[2:] // the default state or entry
	}
	for range 5 { // the format, the help and status texts, the macros
		if _, ok = xstz(); !ok {
			return ff, false
		}
	}
	if ff.kind != 2 {
		return ff, true
	}
	// The entries: an STTB of Unicode strings with no extra data.
	if len(b) < 6 || le.Uint16(b) != 0xFFFF {
		return ff, false
	}
	count := int(le.Uint16(b[2:]))
	b = b[6:]
	for i := 0; i < count && len(ff.entries) < maxChoices; i++ {
		if len(b) < 2 {
			return ff, false
		}
		n := int(le.Uint16(b))
		if 2+2*n > len(b) {
			return ff, false
		}
		ff.entries = append(ff.entries, wideUnits(b[2:2+2*n]))
		b = b[2+2*n:]
	}
	return ff, true
}

// wideUnits reads UTF-16 text, all of it.
func wideUnits(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}
