package goja

import (
	"errors"
	"runtime"
	"testing"
)

func TestMaxStringLength(t *testing.T) {
	const limit = 16
	tests := []struct {
		name   string
		atMax  string // builds a string of exactly limit code units
		overMx string // builds a string of limit+1 code units
	}{
		{"plus operator", `'a'.repeat(15) + 'b'`, `'a'.repeat(16) + 'b'`},
		{"plus assignment", `var s = 'a'.repeat(8); s += s; s`, `var s = 'a'.repeat(8); s += s + 'b'; s`},
		{"plus with a number", `'a'.repeat(15) + 1`, `'a'.repeat(15) + 10`},
		{"template literal", "var s = 'a'.repeat(15); `${s}b`", "var s = 'a'.repeat(15); `${s}bc`"},
		{"template literal over a rope", "var s = 'a'.repeat(7) + 'é'; `${s + s}`", "var s = 'a'.repeat(7) + 'é'; `${s + s}x`"},
		{"unicode", `'é'.repeat(15) + 'é'`, `'é'.repeat(16) + 'é'`},
		{"String.prototype.concat", `'a'.repeat(8).concat('b'.repeat(4), 'c'.repeat(4))`, `'a'.repeat(8).concat('b'.repeat(4), 'c'.repeat(5))`},
		{"String.prototype.repeat", `'ab'.repeat(8)`, `'ab'.repeat(8) + 'c'`},
		{"String.prototype.repeat alone", `'a'.repeat(16)`, `'a'.repeat(17)`},
		{"String.prototype.padStart", `'a'.padStart(16, 'xy')`, `'a'.padStart(17, 'xy')`},
		{"String.prototype.padEnd", `'a'.padEnd(16)`, `'a'.padEnd(17)`},
		{"Array.prototype.join", `['aaaa', 'bbbb', 'cccc'].join('--')`, `['aaaa', 'bbbb', 'cccc'].join('---')`},
		{"Array.prototype.toString", `['aaaaaaa', 'bbbbbbbb'].toString()`, `['aaaaaaaa', 'bbbbbbbb'].toString()`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			vm := New()
			vm.SetMaxStringLength(limit)
			v, err := vm.RunString(tc.atMax)
			if err != nil {
				t.Fatalf("at the limit: %v", err)
			}
			if l := v.(String).Length(); l != limit {
				t.Fatalf("at the limit: got length %d, want %d", l, limit)
			}
			_, err = vm.RunString(tc.overMx)
			assertInvalidStringLength(t, err)
		})
	}
}

func TestMaxStringLengthCatchable(t *testing.T) {
	vm := New()
	vm.SetMaxStringLength(16)
	v, err := vm.RunString(`
	var s = 'a';
	var caught;
	try {
		for (;;) s = s + s;
	} catch (e) {
		caught = e instanceof RangeError && e.message === 'Invalid string length';
	}
	caught && s.length === 16;
	`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.ToBoolean() {
		t.Fatal("expected a catchable RangeError with s left at the limit")
	}
}

func TestMaxStringLengthDefaultIsUnlimited(t *testing.T) {
	vm := New()
	v, err := vm.RunString(`var s = 'a'.repeat(1 << 10); for (var i = 0; i < 10; i++) s = s + s; s.length`)
	if err != nil {
		t.Fatal(err)
	}
	if v.ToInteger() != 1<<20 {
		t.Fatalf("got %v", v)
	}
}

// A doubling loop over a large string must stop at the limit without allocating a string past it.
// Template literals flatten their operands, so a check after flattening would copy the whole rope first.
func TestMaxStringLengthStopsBeforeAllocating(t *testing.T) {
	const limit = 8 << 20
	vm := New()
	vm.SetMaxStringLength(limit)
	if _, err := vm.RunString(`var s = 'x'.repeat(8 << 20);`); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{"for (;;) s = s + s", "for (;;) s = `${s}${s}`", "for (;;) s = s.concat(s)", "s.repeat(2)", "s.padEnd(s.length + 1)"} {
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := vm.RunString(script)
		assertInvalidStringLength(t, err)
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		// The 8 Mi-character string is already allocated. A copy of it would add at least 8 MiB.
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
			t.Fatalf("%s: allocated %d bytes after the limit was reached", script, grew)
		}
	}
}

func assertInvalidStringLength(t *testing.T, err error) {
	t.Helper()
	var ex *Exception
	if !errors.As(err, &ex) {
		t.Fatalf("expected a RangeError, got %v", err)
	}
	obj, ok := ex.Value().(*Object)
	if !ok || obj.Get("name").String() != "RangeError" || obj.Get("message").String() != "Invalid string length" {
		t.Fatalf("expected RangeError: Invalid string length, got %v", ex.Value())
	}
}
