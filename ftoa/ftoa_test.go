package ftoa

import (
	"math"
	"testing"
)

// ftoa is the bignum fallback that FToStr uses when the fast path gives up.
// These tests call it directly, so the fallback is checked in every mode
// rather than only where the fast path happens to fail.

func checkFtoaDigits(t *testing.T, x float64, mode int, biasUp bool, ndigits int, wantDigits string, wantDecPt int) {
	t.Helper()
	buf, decPt := ftoa(x, mode, biasUp, ndigits, nil)
	if string(buf) != wantDigits || decPt != wantDecPt {
		t.Fatalf("ftoa(%g, mode %d, ndigits %d) = (%q, %d), want (%q, %d)",
			x, mode, ndigits, buf, decPt, wantDigits, wantDecPt)
	}
}

// TestFtoaDigits is a fixed set of inputs, each chosen to drive a particular
// branch of ftoa. The comment on each case names the branch. Expected values
// were checked against exact decimal arithmetic.
func TestFtoaDigits(t *testing.T) {
	const (
		modeShortest  = 0
		modePrecision = 2
		modeFixed     = 3
	)
	for _, tc := range []struct {
		name    string
		x       float64
		mode    int
		biasUp  bool
		ndigits int
		digits  string
		decPt   int
	}{
		// Denormal whose significand needs more than 32 bits, so setup takes the high-word branch.
		{"denormal, 52-bit significand", math.Float64frombits(0x000FFFFFFFFFFFFF), modeShortest, false, 0, "2225073858507201", -307},
		// Denormal whose significand needs exactly 33 bits: the smallest value that takes that branch.
		{"denormal, 33-bit significand", math.Ldexp(1, -1042), modeShortest, false, 0, "2121995791", -313},
		// The estimated exponent is one too high, so the bignum path corrects k.
		{"shortest, estimated k too high", 1e23, modeShortest, false, 0, "1", 24},
		// Shortest output of an integer that stops once the remainder is zero.
		{"shortest, integer with exact digits", 100, modeShortest, false, 0, "1", 3},
		// The final digit is rounded up in the shortest search.
		{"shortest, last digit rounds up", 3.023935364090901e-21, modeShortest, false, 0, "3023935364090901", -20},
		// Denormal with shortest output that is a single digit.
		{"shortest, denormal", 1e-323, modeShortest, false, 0, "1", -322},

		// Fast path with k in [-31, -16], which scales by 10^16 in the floating-point loop.
		{"fast path, negative exponent", 1e-20, modePrecision, true, 1, "1", -19},
		// Fast path with a denormal input and enough digits to skip the bignum path.
		{"fast path, denormal", 1e-323, modePrecision, true, 3, "988", -323},
		// Fast path where the estimated exponent is too high and must be corrected.
		{"fast path, estimated k too high", 9.922611991383212e+136, modePrecision, true, 1, "1", 138},
		// Rounding carries through every digit in the bignum path.
		{"precision, carry through nines", math.Nextafter(10, 0), modePrecision, true, 15, "1", 2},
		// Denormal in the bignum path, with the exponent estimate too high and a carry.
		{"precision, denormal with carry", 1e-308, modePrecision, true, 15, "1", -307},
		// Half-up tie that carries into a new leading digit.
		{"precision, tie carries", 99.5, modePrecision, true, 2, "1", 3},
		// Carry into a new leading digit in the fast path.
		{"precision, 9.96 to two digits", 9.96, modePrecision, true, 2, "1", 2},

		// The estimated exponent is too high, and the rounding digit count is one.
		{"fixed, estimated k too high", 9.8e-13, modeFixed, true, 12, "1", -11},
		// Fixed notation with zero digits after the point rounds up to one.
		{"fixed, rounds up to one", 0.6, modeFixed, true, 0, "1", 1},
		// Fixed notation where rounding carries into the fraction.
		{"fixed, carry into fraction", 0.0996, modeFixed, true, 2, "1", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkFtoaDigits(t, tc.x, tc.mode, tc.biasUp, tc.ndigits, tc.digits, tc.decPt)
		})
	}
}
