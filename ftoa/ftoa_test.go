package ftoa

import (
	"math"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// Reference implementations used as test oracles. They are deliberately
// independent of the code under test: decimal digits come from math/big exact
// rational arithmetic (every float64 is a dyadic rational, so no rounding
// happens in the oracle), and rounding follows the ECMAScript rules, which
// pick the larger candidate on exact ties.

// exactRat returns the exact value of a finite float64.
func exactRat(x float64) *big.Rat {
	return new(big.Rat).SetFloat64(x)
}

// ipow10 returns 10^n as a big.Int, n >= 0.
func ipow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// pow10 returns 10^e as an exact rational, e may be negative.
func pow10(e int) *big.Rat {
	if e >= 0 {
		return new(big.Rat).SetInt(ipow10(e))
	}
	return new(big.Rat).SetFrac(big.NewInt(1), ipow10(-e))
}

// roundHalfUp rounds a non-negative rational to the nearest integer, with
// exact ties rounded up.
func roundHalfUp(q *big.Rat) *big.Int {
	t := new(big.Rat).Add(q, big.NewRat(1, 2))
	return new(big.Int).Quo(t.Num(), t.Denom()) // t >= 0, so Quo is floor
}

// refShortest returns the shortest decimal digits that read back as x, and
// the decimal point position n, such that x = 0.d1d2d3... * 10^n. x must be
// positive and finite. The digits come from strconv, whose shortest mode is
// known to be correct.
func refShortest(x float64) (digits string, n int) {
	s := strconv.FormatFloat(x, 'e', -1, 64) // d.dddde±XX
	mant, exp, _ := strings.Cut(s, "e")
	e, err := strconv.Atoi(exp)
	if err != nil {
		panic(err)
	}
	return strings.Replace(mant, ".", "", 1), e + 1
}

// refSignificant returns the p significant digits of x (x > 0), rounded half
// up, and the decimal exponent e of the leading digit, so that
// x is approximately d.ddd * 10^e.
func refSignificant(x float64, p int) (digits string, e int) {
	r := exactRat(x)
	e = int(math.Floor(math.Log10(x)))
	for r.Cmp(pow10(e)) < 0 {
		e--
	}
	for r.Cmp(pow10(e+1)) >= 0 {
		e++
	}
	n := roundHalfUp(new(big.Rat).Quo(r, pow10(e-p+1)))
	if n.Cmp(ipow10(p)) == 0 {
		// The rounding carried into a new leading digit, e.g. 9.96 -> 10.0.
		e++
		n = ipow10(p - 1)
	}
	return n.String(), e
}

// formatExponential renders digits d1d2... and exponent e as
// d1.d2...e±e, the way ECMAScript writes exponential notation.
func formatExponential(digits string, e int) string {
	s := digits[:1]
	if len(digits) > 1 {
		s += "." + digits[1:]
	}
	sign := "+"
	if e < 0 {
		sign = "-"
		e = -e
	}
	return s + "e" + sign + strconv.Itoa(e)
}

// refStandard is Number::toString from the ECMAScript specification, for any
// finite float64.
func refStandard(x float64) string {
	if x == 0 {
		return "0"
	}
	sign := ""
	if x < 0 {
		sign = "-"
		x = -x
	}
	digits, n := refShortest(x)
	k := len(digits)
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	return sign + formatExponential(digits, n-1)
}

// refShortestExponential is Number.prototype.toExponential() with no argument.
func refShortestExponential(x float64) string {
	digits, n := refShortest(x)
	return formatExponential(digits, n-1)
}

// refFixed is Number.prototype.toFixed(f) for x >= 0 and x < 1e21.
func refFixed(x float64, f int) string {
	n := roundHalfUp(new(big.Rat).Mul(exactRat(x), pow10(f))).String()
	if f == 0 {
		return n
	}
	if len(n) <= f {
		n = strings.Repeat("0", f-len(n)+1) + n
	}
	return n[:len(n)-f] + "." + n[len(n)-f:]
}

// refExponential is Number.prototype.toExponential(p-1) for x >= 0, that is,
// exponential notation with p significant digits.
func refExponential(x float64, p int) string {
	if x == 0 {
		return formatExponential(strings.Repeat("0", p), 0)
	}
	return formatExponential(refSignificant(x, p))
}

// refPrecision is Number.prototype.toPrecision(p) for x >= 0.
func refPrecision(x float64, p int) string {
	digits, e := strings.Repeat("0", p), 0
	if x != 0 {
		digits, e = refSignificant(x, p)
	}
	if e < -6 || e >= p {
		return formatExponential(digits, e)
	}
	if e >= 0 {
		if e+1 == len(digits) {
			return digits
		}
		return digits[:e+1] + "." + digits[e+1:]
	}
	return "0." + strings.Repeat("0", -e-1) + digits
}

// randomPositive returns a random positive finite float64. It mixes arbitrary
// magnitudes with dyadic rationals and integers, which produce exact decimal
// ties that exercise the rounding rules.
func randomPositive(rng *rand.Rand) float64 {
	switch rng.Intn(3) {
	case 0:
		return (rng.Float64() + 0.5) * math.Pow(10, float64(rng.Intn(44)-22))
	case 1:
		return float64(rng.Intn(1<<20)+1) / float64(int64(1)<<rng.Intn(12))
	default:
		return float64(rng.Intn(1000000)+1) * math.Pow(10, float64(rng.Intn(8)))
	}
}

// randomFiniteBits returns a positive float64 with uniformly random bits, so
// it covers every exponent, including subnormals.
func randomFiniteBits(rng *rand.Rand) float64 {
	for {
		x := math.Float64frombits(rng.Uint64() &^ (1 << 63))
		if x > 0 && !math.IsInf(x, 0) {
			return x
		}
	}
}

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

func TestFtoaShortest(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		x := randomPositive(rng)
		digits, decPt := refShortest(x)
		checkFtoaDigits(t, x, 0, false, 0, digits, decPt)
	}
	for i := 0; i < 20000; i++ {
		x := randomFiniteBits(rng)
		digits, decPt := refShortest(x)
		checkFtoaDigits(t, x, 0, false, 0, digits, decPt)
	}
}

func TestFtoaPrecision(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	specials := []float64{9.96, 0.9999999999999999, 99.5, 0.0996, 9.5, 1e-300, 5e-324}
	for i := 0; i < 20000; i++ {
		x := randomPositive(rng)
		p := 1 + rng.Intn(30)
		digits, e := refSignificant(x, p)
		checkFtoaDigits(t, x, 2, true, p, strings.TrimRight(digits, "0"), e+1)
	}
	for _, x := range specials {
		for p := 1; p <= 20; p++ {
			digits, e := refSignificant(x, p)
			checkFtoaDigits(t, x, 2, true, p, strings.TrimRight(digits, "0"), e+1)
		}
	}
}

// Mode 3 rounds to a fixed number of digits after the decimal point. Results
// that round to zero are skipped, as their digit representation is not fixed.
func TestFtoaFixed(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 20000; i++ {
		x := randomPositive(rng)
		if x >= 1e21 {
			continue
		}
		f := rng.Intn(21)
		n := refFixed(x, f)
		digits := strings.Replace(n, ".", "", 1)
		if strings.Trim(digits, "0") == "" {
			continue
		}
		intLen := len(n) - f
		if f > 0 {
			intLen = strings.Index(n, ".")
		}
		checkFtoaDigits(t, x, 3, true, f, strings.Trim(digits, "0"), intLen-leadingZeros(digits))
	}
}

// leadingZeros counts the zeros before the first significant digit. It maps
// the fixed-notation string onto ftoa's decimal point position, which counts
// from the first significant digit.
func leadingZeros(digits string) int {
	return len(digits) - len(strings.TrimLeft(digits, "0"))
}
