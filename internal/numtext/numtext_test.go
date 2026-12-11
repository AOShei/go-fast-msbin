package numtext

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"
)

// A number is written as encoding/json writes a float64 (ECMAScript's
// Number::toString): in decimal from 1e-6 up to 1e21, with an exponent
// outside, and in the fewest digits that read back the same; appended
// after what dst holds.
func TestAppend(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "-0"},
		{42, "42"},
		{-7, "-7"},
		{1234567, "1234567"},
		{12345678901, "12345678901"},
		{123456789012345678, "123456789012345680"},
		{1e20, "100000000000000000000"},
		{1e21, "1e+21"},
		{-1.5e300, "-1.5e+300"},
		{0.000012345, "0.000012345"},
		{1e-6, "0.000001"},
		{1e-7, "1e-7"},
		{5e-324, "5e-324"},
		{0.30000000000000004, "0.30000000000000004"},
		{45352.604166666664, "45352.604166666664"},
	}
	for _, c := range cases {
		got := string(Append([]byte("x"), c.v)[1:])
		if s := String(c.v); s != got {
			t.Errorf("%v: String gives %q, Append %q", c.v, s, got)
		}
		if got != c.want {
			t.Errorf("%v: got %q, want %q", c.v, got, c.want)
		}
		if back, err := strconv.ParseFloat(got, 64); err != nil || back != c.v || math.Signbit(back) != math.Signbit(c.v) {
			t.Errorf("%q reads back as %v (%v), not %v", got, back, err, c.v)
		}
		if c.v != 0 || !math.Signbit(c.v) {
			if js, _ := json.Marshal(c.v); string(js) != got {
				t.Errorf("%v: encoding/json writes %s, here %q", c.v, js, got)
			}
		}
	}
}
