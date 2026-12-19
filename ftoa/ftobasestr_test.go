package ftoa

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"
)

func TestFToBaseStr(t *testing.T) {
	if s := FToBaseStr(0.8466400793967279, 36); s != "0.uh8u81s3fz" {
		t.Fatal(s)
	}
	if s := FToBaseStr(-0.8466400793967279, 36); s != "-0.uh8u81s3fz" {
		t.Fatal(s)
	}
	if s := FToBaseStr(-0.5, 2); s != "-0.1" {
		t.Fatal(s)
	}
	if s := FToBaseStr(-1, 8); s != "-1" {
		t.Fatal(s)
	}
	if s := FToBaseStr(math.Copysign(0, -1), 2); s != "0" {
		t.Fatal(s)
	}
}

func TestFToBaseStrZero(t *testing.T) {
	for radix := 2; radix <= 36; radix++ {
		if s := FToBaseStr(0, radix); s != "0" {
			t.Errorf("FToBaseStr(0, %d) = %q", radix, s)
		}
	}
}

func TestFToBaseStrFractionsTable(t *testing.T) {
	for _, tc := range []struct {
		num   float64
		radix int
		want  string
	}{
		{0.5, 2, "0.1"},
		{0.25, 2, "0.01"},
		{0.75, 2, "0.11"},
		{0.75, 4, "0.3"},
		{0.5, 16, "0.8"},
		{255.5, 16, "ff.8"},
		{-255.5, 16, "-ff.8"},
		{0.5, 36, "0.i"},
		{1.5, 36, "1.i"},
		{10.125, 2, "1010.001"},
		{-10.125, 8, "-12.1"},
	} {
		if s := FToBaseStr(tc.num, tc.radix); s != tc.want {
			t.Errorf("FToBaseStr(%v, %d) = %q, want %q", tc.num, tc.radix, s, tc.want)
		}
	}
}

// Integers below 2^53 are exact in float64, so the result must match strconv.
// The values sit on either side of each power of the radix, where the number
// of digits changes.
func TestFToBaseStrIntegers(t *testing.T) {
	for radix := 2; radix <= 36; radix++ {
		values := []int64{0, 1, -1, 1<<53 - 1, -(1<<53 - 1)}
		for p := int64(radix); p < 1<<53; p *= int64(radix) {
			values = append(values, p-1, p, -p)
		}
		for _, n := range values {
			want := strconv.FormatInt(n, radix)
			if s := FToBaseStr(float64(n), radix); s != want {
				t.Fatalf("FToBaseStr(%d, %d) = %q, want %q", n, radix, s, want)
			}
		}
	}
}

// parseBaseStr reads back a number produced by FToBaseStr, exactly.
func parseBaseStr(s string, radix int) (*big.Rat, bool) {
	intPart, fracPart, _ := strings.Cut(s, ".")
	ip, ok := new(big.Int).SetString(intPart, radix)
	if !ok {
		return nil, false
	}
	r := new(big.Rat).SetInt(ip)
	if fracPart != "" {
		fp, ok := new(big.Int).SetString(fracPart, radix)
		if !ok {
			return nil, false
		}
		den := new(big.Int).Exp(big.NewInt(int64(radix)), big.NewInt(int64(len(fracPart))), nil)
		r.Add(r, new(big.Rat).SetFrac(fp, den))
	}
	return r, true
}

// checkFToBaseStrRoundTrip checks that the output for a positive x reads back
// as x. The output is meant to be the shortest string that does so.
func checkFToBaseStrRoundTrip(t *testing.T, x float64, radix int) {
	t.Helper()
	s := FToBaseStr(x, radix)
	r, ok := parseBaseStr(s, radix)
	if !ok {
		t.Fatalf("FToBaseStr(%g, %d) = %q: not a valid base %d number", x, radix, s, radix)
	}
	if f, _ := r.Float64(); f != x {
		t.Fatalf("FToBaseStr(%g, %d) = %q reads back as %g", x, radix, s, f)
	}
	if neg := FToBaseStr(-x, radix); neg != "-"+s {
		t.Fatalf("FToBaseStr(%g, %d) = %q, but for -x got %q", x, radix, s, neg)
	}
}

// Fractions that do not terminate in some radixes, and terminate in others
// (1/3 is exact in radix 3), so every radix sees a mix of cases.
func TestFToBaseStrRoundTrip(t *testing.T) {
	values := []float64{0.1, 1.0 / 3, 2.0 / 3, 123.456, 1e-10}
	for radix := 2; radix <= 36; radix++ {
		for _, x := range values {
			checkFToBaseStrRoundTrip(t, x, radix)
		}
	}
}

// Powers of two have a zero fraction in the significand, which takes a
// special case in the shortest-digit search. They include subnormals.
func TestFToBaseStrPowersOfTwo(t *testing.T) {
	for e := -1074; e <= -1; e++ {
		x := math.Ldexp(1, e)
		for _, radix := range []int{2, 3, 7, 10, 36} {
			checkFToBaseStrRoundTrip(t, x, radix)
		}
	}
}

func TestFToBaseStrBoundaries(t *testing.T) {
	for _, radix := range []int{2, 3, 10, 36} {
		checkFToBaseStrRoundTrip(t, math.SmallestNonzeroFloat64, radix)
		checkFToBaseStrRoundTrip(t, math.Float64frombits(0x000FFFFFFFFFFFFF), radix) // largest subnormal
		checkFToBaseStrRoundTrip(t, math.Float64frombits(0x0010000000000000), radix) // smallest normal
		checkFToBaseStrRoundTrip(t, math.Nextafter(1, 2), radix)
		checkFToBaseStrRoundTrip(t, math.Nextafter(1, 0), radix)
		checkFToBaseStrRoundTrip(t, math.MaxFloat64, radix)
	}
}
