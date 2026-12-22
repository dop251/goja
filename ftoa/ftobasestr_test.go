package ftoa

import (
	"math"
	"math/big"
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

func TestFToBaseStrLargeIntegers(t *testing.T) {
	two63 := math.Ldexp(1, 63)
	two64 := math.Ldexp(1, 64)
	values := []float64{
		math.Nextafter(two63, 0),
		math.Nextafter(two63, math.Inf(1)),
		math.Ldexp(3, 62),
		math.Nextafter(two64, 0),
		math.Nextafter(two64, math.Inf(1)),
		math.MaxFloat64,
	}
	for e := 62; e <= 65; e++ {
		values = append(values, math.Ldexp(1, e))
	}
	for _, sign := range []float64{1, -1} {
		for _, v := range values {
			x := sign * v
			bi, _ := new(big.Float).SetFloat64(x).Int(nil)
			for _, radix := range []int{2, 3, 10, 16, 36} {
				want := bi.Text(radix)
				if s := FToBaseStr(x, radix); s != want {
					t.Fatalf("FToBaseStr(%g, %d) = %q, want %q", x, radix, s, want)
				}
			}
		}
	}
}
