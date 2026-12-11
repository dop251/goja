package ftoa

import (
	"math"
	"math/rand"
	"strconv"
	"testing"
)

func _testFToStr(num float64, mode FToStrMode, precision int, expected string, t *testing.T) {
	buf := FToStr(num, mode, precision, nil)
	if s := string(buf); s != expected {
		t.Fatalf("expected: '%s', actual: '%s", expected, s)
	}
	if !math.IsNaN(num) && num != 0 && !math.Signbit(num) {
		_testFToStr(-num, mode, precision, "-"+expected, t)
	}
}

func testFToStr(num float64, mode FToStrMode, precision int, expected string, t *testing.T) {
	t.Run("", func(t *testing.T) {
		t.Parallel()
		_testFToStr(num, mode, precision, expected, t)
	})
}

func TestDtostr(t *testing.T) {
	testFToStr(0, ModeStandard, 0, "0", t)
	testFToStr(1, ModeStandard, 0, "1", t)
	testFToStr(9007199254740991, ModeStandard, 0, "9007199254740991", t)
	testFToStr(math.MaxInt64, ModeStandardExponential, 0, "9.223372036854776e+18", t)
	testFToStr(1e-5, ModeFixed, 1, "0.0", t)
	testFToStr(8.85, ModeExponential, 2, "8.8e+0", t)
	testFToStr(885, ModeExponential, 2, "8.9e+2", t)
	testFToStr(25, ModeExponential, 1, "3e+1", t)
	testFToStr(1e-6, ModeFixed, 7, "0.0000010", t)
	testFToStr(math.Pi, ModeStandardExponential, 0, "3.141592653589793e+0", t)
	testFToStr(math.Inf(1), ModeStandard, 0, "Infinity", t)
	testFToStr(math.NaN(), ModeStandard, 0, "NaN", t)
	testFToStr(math.SmallestNonzeroFloat64, ModeExponential, 40, "4.940656458412465441765687928682213723651e-324", t)
	testFToStr(3.5844466002796428e+298, ModeStandard, 0, "3.5844466002796428e+298", t)
	testFToStr(math.Float64frombits(0x0010000000000000), ModeStandard, 0, "2.2250738585072014e-308", t) // smallest normal
	testFToStr(math.Float64frombits(0x000FFFFFFFFFFFFF), ModeStandard, 0, "2.225073858507201e-308", t)  // largest denormal
	testFToStr(4294967272.0, ModePrecision, 14, "4294967272.0000", t)
	testFToStr(0.7016570306969449, ModeStandard, 0, "0.7016570306969449", t)
	// rounding carry must not corrupt the sign prefix of negative numbers
	testFToStr(-9.5e-8, ModeExponential, 1, "-1e-7", t)
	testFToStr(-9.5e-8, ModePrecision, 1, "-1e-7", t)
	testFToStr(-9.999e-9, ModeExponential, 3, "-1.00e-8", t)
	testFToStr(-99.99, ModePrecision, 3, "-100", t)
	testFToStr(-999.9, ModeExponential, 2, "-1.0e+3", t)
	testFToStr(9.5e-8, ModeExponential, 1, "1e-7", t)
	// denormals whose significand fits in the low 32 bits, formatted via the bignum path
	testFToStr(8.71480397e-316, ModeExponential, 43, "8.714803966741655806370112204023324911003846e-316", t)
	testFToStr(6.680563e-318, ModePrecision, 52, "6.680562977463457684203334355334870790785116277627880e-318", t)
	testFToStr(1.2885e-320, ModePrecision, 85, "1.288523204353970987212491411800321339128075965218158985621927459961761722960704424865e-320", t)
	testFToStr(5e-324, ModePrecision, 30, "4.94065645841246544176568792868e-324", t)
	testFToStr(5.926951896e-315, ModePrecision, 28, "5.926951896027485167797508778e-315", t) // used to hang in pow5mult
}

func BenchmarkDtostrSmall(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		FToStr(math.Pi, ModeStandardExponential, 0, buf[:0])
	}
}

func BenchmarkDtostrShort(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		FToStr(3.1415, ModeStandard, 0, buf[:0])
	}
}

func BenchmarkDtostrFixed(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		FToStr(math.Pi, ModeFixed, 4, buf[:0])
	}
}

func BenchmarkDtostrBig(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		FToStr(math.SmallestNonzeroFloat64, ModeExponential, 40, buf[:0])
	}
}

func BenchmarkAppendFloatBig(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		strconv.AppendFloat(buf[:0], math.SmallestNonzeroFloat64, 'e', 40, 64)
	}
}

func BenchmarkAppendFloatSmall(b *testing.B) {
	var buf [128]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		strconv.AppendFloat(buf[:0], math.Pi, 'e', -1, 64)
	}
}

var allFToStrModes = []FToStrMode{
	ModeStandard,
	ModeStandardExponential,
	ModeFixed,
	ModeExponential,
	ModePrecision,
}

func expectFToStr(t *testing.T, x float64, mode FToStrMode, prec int, want string) {
	t.Helper()
	if got := string(FToStr(x, mode, prec, nil)); got != want {
		t.Errorf("FToStr(%g, mode %d, precision %d) = %q, want %q", x, mode, prec, got, want)
	}
}

// expectFToStrBothSigns checks x and -x, for a positive x.
func expectFToStrBothSigns(t *testing.T, x float64, mode FToStrMode, prec int, want string) {
	t.Helper()
	expectFToStr(t, x, mode, prec, want)
	expectFToStr(t, -x, mode, prec, "-"+want)
}

func TestFToStrNonFinite(t *testing.T) {
	for _, mode := range allFToStrModes {
		for _, prec := range []int{0, 1, 5} {
			expectFToStr(t, math.NaN(), mode, prec, "NaN")
			expectFToStr(t, math.Inf(1), mode, prec, "Infinity")
			expectFToStr(t, math.Inf(-1), mode, prec, "-Infinity")
		}
	}
}

func TestFToStrZero(t *testing.T) {
	negZero := math.Copysign(0, -1)
	for _, x := range []float64{0, negZero} {
		expectFToStr(t, x, ModeStandard, 0, "0")
		expectFToStr(t, x, ModeStandardExponential, 0, "0e+0")
		expectFToStr(t, x, ModeFixed, 0, "0")
		expectFToStr(t, x, ModeFixed, 2, "0.00")
		expectFToStr(t, x, ModeExponential, 3, "0.00e+0")
		expectFToStr(t, x, ModePrecision, 3, "0.00")
	}
}

func TestFToStrStandardTable(t *testing.T) {
	// Variables, not constants: constant arithmetic is exact and would give 0.3.
	a, b := 0.1, 0.2
	for _, tc := range []struct {
		x    float64
		want string
	}{
		{a + b, "0.30000000000000004"},
		{1, "1"},
		{1.5, "1.5"},
		{100, "100"},
		{123456789012345680000, "123456789012345680000"}, // 21 integer digits: still fixed
		{1e21, "1e+21"}, // 22 integer digits: exponential
		{1.2345e21, "1.2345e+21"},
		{0.000001, "0.000001"}, // smallest value written in fixed notation
		{0.0000015, "0.0000015"},
		{1e-7, "1e-7"},
		{1.5e-7, "1.5e-7"},
		{5e-324, "5e-324"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
	} {
		expectFToStrBothSigns(t, tc.x, ModeStandard, 0, tc.want)
	}
}

func TestFToStrFixedLargeValues(t *testing.T) {
	// ModeFixed switches to exponential notation at 1e21, as toFixed does.
	expectFToStrBothSigns(t, 1e21, ModeFixed, 2, "1e+21")
	expectFToStrBothSigns(t, 1.5e21, ModeFixed, 0, "1.5e+21")
	expectFToStrBothSigns(t, 1e20, ModeFixed, 2, "100000000000000000000.00")
	expectFToStrBothSigns(t, 123.456, ModeFixed, 10, "123.4560000000")
}

func TestFToStrFixedRounding(t *testing.T) {
	for _, tc := range []struct {
		x    float64
		prec int
		want string
	}{
		{0.5, 0, "1"},        // exact tie rounds up, not to even
		{2.5, 0, "3"},        // exact tie rounds up
		{1.005, 2, "1.00"},   // 1.005 is stored as 1.00499999999999989...
		{0.125, 2, "0.13"},   // exact tie rounds up
		{0.375, 2, "0.38"},   // exact tie rounds up
		{1e-5, 1, "0.0"},     // rounds to zero
		{9.96, 1, "10.0"},    // carry into a new digit
		{0.0004, 3, "0.000"}, // rounds to zero, padded
		{1e-6, 7, "0.0000010"},
	} {
		expectFToStrBothSigns(t, tc.x, ModeFixed, tc.prec, tc.want)
	}
}

func TestFToStrExponentialTable(t *testing.T) {
	for _, tc := range []struct {
		x    float64
		prec int
		want string
	}{
		{123456, 3, "1.23e+5"},
		{123456, 1, "1e+5"},
		{0.000123, 2, "1.2e-4"},
		{9.96, 2, "1.0e+1"}, // carry into a new digit
		{999, 1, "1e+3"},
		{5e-324, 1, "5e-324"},
		{math.MaxFloat64, 3, "1.80e+308"},
	} {
		expectFToStrBothSigns(t, tc.x, ModeExponential, tc.prec, tc.want)
	}
}

func TestFToStrPrecisionTable(t *testing.T) {
	for _, tc := range []struct {
		x    float64
		prec int
		want string
	}{
		{123.456, 6, "123.456"},
		{123.456, 2, "1.2e+2"},     // precision smaller than the integer digits
		{123.456, 3, "123"},        // exact digits, no fraction
		{99.99, 3, "100"},          // carry into a new digit
		{0.000001, 2, "0.0000010"}, // exponent -6 is still fixed
		{0.0000001, 2, "1.0e-7"},   // exponent -7 is exponential
		{1e21, 3, "1.00e+21"},
		{0.5, 1, "0.5"},
		{0.5, 3, "0.500"},
	} {
		expectFToStrBothSigns(t, tc.x, ModePrecision, tc.prec, tc.want)
	}
}

// FToStr appends to the buffer it is given and must leave existing bytes alone.
func TestFToStrAppendsToBuffer(t *testing.T) {
	cases := []struct {
		x    float64
		mode FToStrMode
		prec int
		want string
	}{
		{1.5, ModeStandard, 0, "x=1.5"},
		{-0.5, ModeStandard, 0, "x=-0.5"},
		{-0.5, ModeFixed, 2, "x=-0.50"},
		{123.456, ModeExponential, 2, "x=1.2e+2"},
		{123.456, ModePrecision, 4, "x=123.5"},
		{0.0001, ModeFixed, 2, "x=0.00"},
		{0, ModeStandard, 0, "x=0"},
		{math.Inf(-1), ModeFixed, 2, "x=-Infinity"},
	}
	for _, tc := range cases {
		// One buffer that must grow, and one with spare capacity.
		for _, buf := range [][]byte{make([]byte, 2), make([]byte, 2, 64)} {
			copy(buf, "x=")
			got := string(FToStr(tc.x, tc.mode, tc.prec, buf))
			if got != tc.want {
				t.Errorf("FToStr(%g, mode %d, %d) into prefixed buffer = %q, want %q",
					tc.x, tc.mode, tc.prec, got, tc.want)
			}
		}
	}
}

func TestFToStrStandardMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for range 20000 {
		x := randomPositive(rng)
		expectFToStrBothSigns(t, x, ModeStandard, 0, refStandard(x))
		expectFToStrBothSigns(t, x, ModeStandardExponential, 0, refShortestExponential(x))
	}
	for range 20000 {
		x := randomFiniteBits(rng)
		expectFToStrBothSigns(t, x, ModeStandard, 0, refStandard(x))
		expectFToStrBothSigns(t, x, ModeStandardExponential, 0, refShortestExponential(x))
	}
}

func TestFToStrFixedMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for range 20000 {
		x := randomPositive(rng)
		if x >= 1e21 {
			continue // ModeFixed switches to standard notation there
		}
		prec := rng.Intn(21)
		expectFToStrBothSigns(t, x, ModeFixed, prec, refFixed(x, prec))
	}
	for range 5000 {
		// Tiny values, which mostly round to zero.
		x := (rng.Float64() + 0.5) * math.Pow(10, float64(-rng.Intn(30)))
		prec := rng.Intn(21)
		expectFToStrBothSigns(t, x, ModeFixed, prec, refFixed(x, prec))
	}
}

func TestFToStrExponentialMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for range 20000 {
		x := randomPositive(rng)
		prec := 1 + rng.Intn(25)
		expectFToStrBothSigns(t, x, ModeExponential, prec, refExponential(x, prec))
	}
	for range 5000 {
		x := randomFiniteBits(rng)
		prec := 1 + rng.Intn(60)
		expectFToStrBothSigns(t, x, ModeExponential, prec, refExponential(x, prec))
	}
}

func TestFToStrPrecisionMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for range 20000 {
		x := randomPositive(rng)
		prec := 1 + rng.Intn(25)
		expectFToStrBothSigns(t, x, ModePrecision, prec, refPrecision(x, prec))
	}
	for range 5000 {
		x := randomFiniteBits(rng)
		prec := 1 + rng.Intn(60)
		expectFToStrBothSigns(t, x, ModePrecision, prec, refPrecision(x, prec))
	}
}
