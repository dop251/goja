package goja

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestJSONMarshalObject(t *testing.T) {
	vm := New()
	o := vm.NewObject()
	o.Set("test", 42)
	o.Set("testfunc", vm.Get("Error"))
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"test":42}` {
		t.Fatalf("Unexpected value: %s", b)
	}
}

func TestJSONMarshalGoDate(t *testing.T) {
	vm := New()
	o := vm.NewObject()
	o.Set("test", time.Unix(86400, 0).UTC())
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"test":"1970-01-02T00:00:00Z"}` {
		t.Fatalf("Unexpected value: %s", b)
	}
}

func TestJSONMarshalObjectCircular(t *testing.T) {
	vm := New()
	o := vm.NewObject()
	o.Set("o", o)
	_, err := json.Marshal(o)
	if err == nil {
		t.Fatal("Expected error")
	}
	if !strings.HasSuffix(err.Error(), "Converting circular structure to JSON") {
		t.Fatalf("Unexpected error: %v", err)
	}
}

func TestJSONStringifyMaxCallStackSize(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"toJSON", `
			let n = 0;
			const o = {toJSON() { return ++n < 1000 ? {a: o} : 1 }};
			JSON.stringify(o)`},
		{"replacer", `
			let n = 0;
			JSON.stringify({}, () => ++n < 1000 ? {a: 1} : 1)`},
		{"nested objects", `
			let o = {};
			for (let i = 0; i < 1000; i++) o = {a: o};
			JSON.stringify(o)`},
		{"nested arrays", `
			let a = [];
			for (let i = 0; i < 1000; i++) a = [a];
			JSON.stringify(a)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm := New()
			vm.SetMaxCallStackSize(100)
			_, err := vm.RunString(tc.script)
			var ex *Exception
			if !errors.As(err, &ex) || !strings.HasPrefix(ex.Error(), "RangeError: Maximum call stack size exceeded") {
				t.Fatalf("expected a RangeError, got %T: %v", err, err)
			}
			v, err := vm.RunString(`JSON.stringify({a: [1]})`)
			if err != nil {
				t.Fatal(err)
			}
			if s := v.String(); s != `{"a":[1]}` {
				t.Fatal(s)
			}
		})
	}
}

func TestJSONMarshalMaxCallStackSize(t *testing.T) {
	vm := New()
	vm.SetMaxCallStackSize(100)
	v, err := vm.RunString(`
	let o = {};
	for (let i = 0; i < 1000; i++) o = {a: o};
	o
	`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = json.Marshal(v)
	var ex *Exception
	if !errors.As(err, &ex) || !strings.HasPrefix(ex.Error(), "RangeError: Maximum call stack size exceeded") {
		t.Fatalf("expected a RangeError, got %T: %v", err, err)
	}
}

func TestJSONStringifyWithinMaxCallStackSize(t *testing.T) {
	vm := New()
	vm.SetMaxCallStackSize(100)
	v, err := vm.RunString(`
	let a = [];
	for (let i = 0; i < 90; i++) a = [a];
	JSON.stringify(a)
	`)
	if err != nil {
		t.Fatal(err)
	}
	if s, exp := v.String(), strings.Repeat("[", 91)+strings.Repeat("]", 91); s != exp {
		t.Fatal(s)
	}
}

func TestJSONStringifyCircularWrappedGo(t *testing.T) {
	type CircularType struct {
		Self *CircularType
	}
	vm := New()
	v := CircularType{}
	v.Self = &v
	vm.Set("v", &v)
	_, err := vm.RunString("JSON.stringify(v)")
	if err == nil {
		t.Fatal("Expected error")
	}
	if !strings.HasPrefix(err.Error(), "TypeError: Converting circular structure to JSON") {
		t.Fatalf("Unexpected error: %v", err)
	}
}

func TestJSONParseReviver(t *testing.T) {
	// example from
	// https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/JSON/parse
	const SCRIPT = `
	JSON.parse('{"p": 5}', function(key, value) {
	  return typeof value === 'number'
        ? value * 2 // return value * 2 for numbers
	    : value     // return everything else unchanged
	 })["p"]
	`

	testScript(SCRIPT, intToValue(10), t)
}

func TestJSONParseNumberOverflow(t *testing.T) {
	const SCRIPT = `
	JSON.parse('1e400') === Infinity &&
	JSON.parse('-1e400') === -Infinity &&
	JSON.parse('[1e309, -1e309]').join() === 'Infinity,-Infinity' &&
	JSON.parse('{"a": 123e999}').a === Infinity &&
	JSON.parse('1e-400') === 0 &&
	Object.is(JSON.parse('-0'), -0) &&
	Object.is(JSON.parse('-1e-400'), -0) &&
	JSON.parse('123456789012345678901234567890') === 123456789012345678901234567890 &&
	JSON.parse('[0.1, 1E2, -5e-1]').join() === '0.1,100,-0.5'
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestJSONStringifyIndentAfterEmpty(t *testing.T) {
	const SCRIPT = `
	JSON.stringify({a: [], b: 1}, null, 2) === '{\n  "a": [],\n  "b": 1\n}' &&
	JSON.stringify({a: {}, b: 1}, null, 2) === '{\n  "a": {},\n  "b": 1\n}' &&
	JSON.stringify({a: {b: {}}, c: 1}, null, 2) === '{\n  "a": {\n    "b": {}\n  },\n  "c": 1\n}' &&
	JSON.stringify({a: [], b: {c: 1}}, null, 2) === '{\n  "a": [],\n  "b": {\n    "c": 1\n  }\n}' &&
	JSON.stringify({a: {}, b: [1]}, null, 2) === '{\n  "a": {},\n  "b": [\n    1\n  ]\n}' &&
	JSON.stringify({a: {b: {}}, c: {d: 1}}, null, 2) === '{\n  "a": {\n    "b": {}\n  },\n  "c": {\n    "d": 1\n  }\n}' &&
	JSON.stringify([[], 1, {}, 2], null, 2) === '[\n  [],\n  1,\n  {},\n  2\n]'
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestQuoteMalformedSurrogatePair(t *testing.T) {
	testScript(`JSON.stringify("\uD800")`, asciiString(`"\ud800"`), t)
}

func TestEOFWrapping(t *testing.T) {
	vm := New()

	_, err := vm.RunString("JSON.parse('{')")
	if err == nil {
		t.Fatal("Expected error")
	}

	if !strings.Contains(err.Error(), "Unexpected end of JSON input") {
		t.Fatalf("Error doesn't contain human-friendly wrapper: %v", err)
	}
}

type testMarshalJSONErrorStruct struct {
	e error
}

func (s *testMarshalJSONErrorStruct) MarshalJSON() ([]byte, error) {
	return nil, s.e
}

func TestMarshalJSONError(t *testing.T) {
	vm := New()
	v := testMarshalJSONErrorStruct{e: errors.New("test error")}
	vm.Set("v", &v)
	_, err := vm.RunString("JSON.stringify(v)")
	if !errors.Is(err, v.e) {
		t.Fatalf("Unexpected error: %v", err)
	}
}

func BenchmarkJSONStringify(b *testing.B) {
	b.StopTimer()
	vm := New()
	var createObj func(level int) *Object
	createObj = func(level int) *Object {
		o := vm.NewObject()
		o.Set("field1", "test")
		o.Set("field2", 42)
		if level > 0 {
			level--
			o.Set("obj1", createObj(level))
			o.Set("obj2", createObj(level))
		}
		return o
	}

	o := createObj(3)
	json := vm.Get("JSON").(*Object)
	stringify, _ := AssertFunction(json.Get("stringify"))
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		stringify(nil, o)
	}
}
