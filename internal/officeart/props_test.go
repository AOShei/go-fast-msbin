package officeart

import (
	"encoding/binary"
	"testing"
)

// opt writes the body of an OPT record: the properties' numbers and
// values, then the bytes of those that have them, in order.
func opt(props []prop) (inst uint16, body []byte) {
	var data []byte
	for _, q := range props {
		id, v := q.id, q.v
		if q.complex {
			id |= 0x8000
			v = uint32(len(q.data))
			data = append(data, q.data...)
		}
		body = binary.LittleEndian.AppendUint16(body, id)
		body = binary.LittleEndian.AppendUint32(body, v)
	}
	return uint16(len(props)), append(body, data...)
}

// A table of 4,095 properties, the most an OPT record holds, is read in
// full; a property given twice, in the same table or a later one, keeps
// the later number, and its bytes where the later one has them. Reset
// empties the shape's properties for the next shape, the marks of their
// numbers with them.
func TestLargePropertyTable(t *testing.T) {
	var big []prop
	for i := 0; i < 4000; i++ {
		big = append(big, prop{id: uint16(i*4 + 2), v: uint32(i)})
	}
	big = append(big, prop{id: PropShapeName, complex: true, data: []byte{'A', 0, 'B', 0}})
	// The same numbers again, later in the same table.
	for i := 0; i < 94; i++ {
		big = append(big, prop{id: uint16(i*4 + 2), v: uint32(100000 + i)})
	}
	if len(big) != 4095 {
		t.Fatalf("%d properties", len(big))
	}
	var p Props
	inst, body := opt(big)
	p.ReadProps(inst, body)
	// A later table: a number again, and the name again without bytes.
	inst, body = opt([]prop{{id: 3996*4 + 2, v: 7}, {id: PropShapeName, v: 9}, {id: 1, v: 11}})
	p.ReadProps(inst, body)
	if len(p.props) != 4002 {
		t.Errorf("%d properties kept", len(p.props))
	}
	for i := 0; i < 4000; i++ {
		want := uint32(i)
		switch {
		case i < 94:
			want = uint32(100000 + i)
		case i == 3996:
			want = 7
		}
		if v, ok := p.Value(uint16(i*4 + 2)); !ok || v != want {
			t.Fatalf("property %d: %d %v, want %d", i*4+2, v, ok, want)
		}
	}
	if v, ok := p.Value(1); !ok || v != 11 {
		t.Errorf("property 1: %d %v", v, ok)
	}
	if v, _ := p.Value(PropShapeName); v != 9 || p.String(PropShapeName) != "AB" {
		t.Errorf("the name: %d %q", v, p.String(PropShapeName))
	}
	if _, ok := p.Value(3); ok {
		t.Error("a property not given is there")
	}
	// The next shape starts with nothing.
	p.Reset()
	inst, body = opt([]prop{{id: 8, v: 1}, {id: 8, v: 2}})
	p.ReadProps(inst, body)
	if v, ok := p.Value(8); !ok || v != 2 || len(p.props) != 1 {
		t.Errorf("after Reset: %d %v, %d properties", v, ok, len(p.props))
	}
	if _, ok := p.Value(6); ok {
		t.Error("a property of the shape before is still there")
	}
}

// Adding the properties of a large table takes time in proportion to
// their number: each is added without a search through the others.
func BenchmarkLargePropertyTable(b *testing.B) {
	var big []prop
	for i := 0; i < 4095; i++ {
		big = append(big, prop{id: uint16(i), v: uint32(i)})
	}
	inst, body := opt(big)
	var p Props
	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.ReadProps(inst, body)
	}
}
