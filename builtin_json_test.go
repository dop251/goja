package goja

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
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

func TestJSONPlainASCIIPrefix(t *testing.T) {
	vm := New()
	parse, _ := AssertFunction(vm.Get("JSON").(*Object).Get("parse"))
	stringify, _ := AssertFunction(vm.Get("JSON").(*Object).Get("stringify"))
	prefix := strings.Repeat("abc", 100)
	for _, suffix := range []string{"", "\x00", "\x1f", " ", "\"", "\\", "\x7f", "é", "😀\n"} {
		want := prefix + suffix
		quoted, err := stringify(nil, vm.ToValue(want))
		if err != nil || !json.Valid([]byte(quoted.String())) {
			t.Fatalf("stringify suffix %q: %v, %v", suffix, quoted, err)
		}
		got, err := parse(nil, vm.ToValue(quoted.String()))
		if err != nil || got.String() != want {
			t.Fatalf("parse suffix %q: %v, %v", suffix, got, err)
		}
	}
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

func TestJSONParseUnexpectedTokenUnicode(t *testing.T) {
	vm := New()
	parse, _ := AssertFunction(vm.Get("JSON").(*Object).Get("parse"))
	cases := []struct {
		input string
		want  string
	}{
		{`["😀", "0123456789", é]`, "Unexpected token é in JSON at position 21"},
		{`["0123456789abcdef", 😀]`, "Unexpected token 😀 in JSON at position 21"},
	}
	for _, tc := range cases {
		imported := vm.ToValue(tc.input)
		if _, ok := imported.(*importedString); !ok {
			t.Fatalf("expected *importedString for %q, got %T", tc.input, imported)
		}
		_, importedErr := parse(nil, imported)
		_, nativeErr := parse(nil, newStringValue(tc.input))
		if importedErr == nil || nativeErr == nil {
			t.Fatalf("expected SyntaxError for %q: imported=%v native=%v", tc.input, importedErr, nativeErr)
		}
		if !strings.Contains(importedErr.Error(), tc.want) {
			t.Fatalf("imported error = %q, want substring %q", importedErr.Error(), tc.want)
		}
		if importedErr.Error() != nativeErr.Error() {
			t.Fatalf("error mismatch: imported=%q native=%q", importedErr.Error(), nativeErr.Error())
		}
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

func TestJSONParseConformance(t *testing.T) {
	const SCRIPT = `
	function assert(v, msg) { if (!v) { throw new Error(msg); } }
	function assertThrowsSyntax(fn, msg) {
		try {
			fn();
		} catch (e) {
			assert(e instanceof SyntaxError, msg + ": expected SyntaxError, got " + e);
			return;
		}
		throw new Error(msg + ": expected to throw");
	}

	// numbers
	assert(JSON.parse('42') === 42, "int");
	assert(JSON.parse('-1') === -1, "negative int");
	assert(Object.is(JSON.parse('-0'), -0), "-0");
	assert(Object.is(JSON.parse('-0.0'), -0), "-0.0");
	assert(JSON.parse('1e999') === Infinity, "1e999");
	assert(JSON.parse('-1e999') === -Infinity, "-1e999");
	assert(JSON.parse('9007199254740993') === 9007199254740992, "2^53+1 rounds");
	assert(JSON.parse('123456789012345678901234567890') === 1.2345678901234568e+29, "big int to float");
	assert(JSON.parse('1.5') === 1.5, "float");
	assert(JSON.parse('1.0') === 1, "1.0");
	assert(JSON.parse('0.5e2') === 50, "exponent");
	assert(JSON.parse('5E-1') === 0.5, "neg exponent");
	assert(JSON.parse('1e+2') === 100, "plus exponent");

	// strings
	assert(JSON.parse('"abc"') === "abc", "plain string");
	assert(JSON.parse('""') === "", "empty string");
	assert(JSON.parse('"\\u0041"') === "A", "\\u escape");
	assert(JSON.parse('"\\ud800"').charCodeAt(0) === 0xD800, "lone high surrogate preserved");
	assert(JSON.parse('"\\udc00"').charCodeAt(0) === 0xDC00, "lone low surrogate preserved");
	assert(JSON.parse('"\\ud83d\\ude00"') === "\ud83d\ude00", "surrogate pair");
	assert(JSON.parse('"\\"\\\\\\/\\b\\f\\n\\r\\t"') === "\"\\/\b\f\n\r\t", "escapes");
	assert(JSON.parse('"héllo日本"') === "héllo日本", "raw unicode");

	// Construct the input in JavaScript so raw code units reach JSON.parse.
	const high = String.fromCharCode(0xd800), low = String.fromCharCode(0xdc00);
	const parseString = s => JSON.parse('"' + s + '"');
	assert(parseString(high) === high && parseString(low) === low, "raw lone surrogates");
	assert(parseString(high + '\\udc00') === high + low, "raw high, escaped low");
	assert(parseString('\\ud800' + low) === high + low, "escaped high, raw low");
	assert(parseString('\\\\' + high + '\\n' + low) === '\\' + high + '\n' + low, "escaped spans");
	assert(parseString('x'.repeat(50) + high).charCodeAt(50) === 0xd800, "concatenated input");
	assert(JSON.stringify(parseString(low)) === '"\\udc00"', "raw surrogate round trip");
	const mixed = JSON.parse('["' + high + '",1.25e2,true,false,null,-0]');
	assert(mixed[0] === high && mixed[1] === 125 && mixed[2] === true && mixed[3] === false &&
		mixed[4] === null && Object.is(mixed[5], -0), "UTF-16 input with numbers and literals");

	// literals, arrays, objects
	assert(JSON.parse('true') === true, "true");
	assert(JSON.parse('false') === false, "false");
	assert(JSON.parse('null') === null, "null");
	assert(JSON.parse('[]').length === 0, "empty array");
	assert(JSON.parse('[1,[2,[3]]]')[1][1][0] === 3, "nested array");
	assert(Object.keys(JSON.parse('{}')).length === 0, "empty object");
	assert(JSON.parse('{"a":{"b":2}}').a.b === 2, "nested object");
	assert(JSON.parse('{"a":1,"a":2}').a === 2, "duplicate key last wins");
	assert(JSON.parse(' \t\r\n1 \t\r\n' ) === 1, "whitespace");
	var protoObj = JSON.parse('{"__proto__":{"x":1}}');
	assert(Object.getPrototypeOf(protoObj) === Object.prototype, "__proto__ is own property");
	assert(protoObj.__proto__.x === 1, "__proto__ value");
	var uniKeys = JSON.parse('{"ключ":1,"\\u043a\\u043b\\u044e\\u04472":2}');
	assert(uniKeys["ключ"] === 1 && uniKeys["ключ2"] === 2, "unicode keys");
	const keys = JSON.parse('{"' + high + '":1,"' + low + '":2,"\ufffd":3,"\\ud800":4,"":5}');
	assert(Object.keys(keys).length === 4 && keys[high] === 4 && keys[low] === 2 &&
		keys["\ufffd"] === 3 && keys[""] === 5, "distinct and duplicate UTF-16 keys");
	assert(JSON.stringify(keys, [low, new String(high), low]) === '{"\\udc00":2,"\\ud800":4}',
		"UTF-16 keys in replacer list");

	// Equal-length keys with matching first and last bytes share a cache slot.
	const collided = JSON.parse('{"a0z":0,"a1z":1,"a2z":2,"a3z":3,"a4z":4,"a5z":5,"a6z":6,' +
		'"a7z":7,"a8z":8,"a1z":10,"a\\u0030z":11,"":12,"2":13,"__proto__":14}');
	assert(Object.keys(collided).join(",") === "2,a0z,a1z,a2z,a3z,a4z,a5z,a6z,a7z,a8z,,__proto__",
		"key collisions and duplicate keys preserve enumeration order");
	assert(collided.a0z === 11 && collided.a1z === 10 && collided.a2z === 2 && collided[""] === 12 &&
		collided.__proto__ === 14 && Object.getPrototypeOf(collided) === Object.prototype,
		"colliding keys keep distinct values and normal property semantics");

	// syntax errors
	assertThrowsSyntax(function() { JSON.parse('') }, "empty");
	assertThrowsSyntax(function() { JSON.parse('  ') }, "whitespace only");
	assertThrowsSyntax(function() { JSON.parse('{') }, "unterminated object");
	assertThrowsSyntax(function() { JSON.parse('[1,') }, "unterminated array");
	assertThrowsSyntax(function() { JSON.parse('"abc') }, "unterminated string");
	assertThrowsSyntax(function() { JSON.parse('tru') }, "bad literal");
	assertThrowsSyntax(function() { JSON.parse('truex') }, "literal with trailing");
	assertThrowsSyntax(function() { JSON.parse('01') }, "leading zero");
	assertThrowsSyntax(function() { JSON.parse('1.') }, "trailing dot");
	assertThrowsSyntax(function() { JSON.parse('.5') }, "leading dot");
	assertThrowsSyntax(function() { JSON.parse('+1') }, "leading plus");
	assertThrowsSyntax(function() { JSON.parse('-') }, "bare minus");
	assertThrowsSyntax(function() { JSON.parse('1e') }, "bare exponent");
	assertThrowsSyntax(function() { JSON.parse('NaN') }, "NaN");
	assertThrowsSyntax(function() { JSON.parse("'abc'") }, "single quotes");
	assertThrowsSyntax(function() { JSON.parse('[1,]') }, "trailing comma array");
	assertThrowsSyntax(function() { JSON.parse('{"a":1,}') }, "trailing comma object");
	assertThrowsSyntax(function() { JSON.parse('{"a" 1}') }, "missing colon");
	assertThrowsSyntax(function() { JSON.parse('{a:1}') }, "unquoted key");
	assertThrowsSyntax(function() { JSON.parse('1 2') }, "trailing garbage");
	assertThrowsSyntax(function() { JSON.parse('"a\tb"') }, "raw control char");
	assertThrowsSyntax(function() { JSON.parse('"\\uZZZZ"') }, "bad hex escape");
	assertThrowsSyntax(function() { JSON.parse('"\\x41"') }, "bad escape");
	assertThrowsSyntax(() => JSON.parse('["' + high + '",' + low + ']'), "surrogate outside string");
	assertThrowsSyntax(() => parseString('\\' + high), "surrogate in escape");
	assertThrowsSyntax(() => parseString('\\u00' + low + '0'), "surrogate in hex escape");
	assertThrowsSyntax(() => JSON.parse('1\u0130'), "non-ASCII unit with a digit as its low byte");

	// round-trip
	var obj = {a: [1, -2.5, "x", true, null, {b: "\ud800\u00e9"}], c: -0.125};
	assert(JSON.stringify(JSON.parse(JSON.stringify(obj))) === JSON.stringify(obj), "round trip");
	`
	testScript(SCRIPT, _undefined, t)
}

func TestJSONParseDepthLimit(t *testing.T) {
	vm := New()
	_, err := vm.RunString(`JSON.parse("[".repeat(20000) + "]".repeat(20000))`)
	if err == nil {
		t.Fatal("Expected error")
	}
	if !strings.Contains(err.Error(), "SyntaxError") {
		t.Fatalf("Unexpected error: %v", err)
	}
}

func TestJSONParsedObjectStorage(t *testing.T) {
	vm := New()
	parsed := vm.parseJSON(asciiString(`{"a":1,"b":2}`)).(*Object)
	ordinary, err := vm.RunString(`({a: 3, b: 4})`)
	if err != nil {
		t.Fatal(err)
	}
	tiny, ok := parsed.self.(*tinyObject)
	if !ok {
		t.Fatalf("expected tinyObject, got %T", parsed.self)
	}
	if other, ok := ordinary.(*Object).self.(*tinyObject); !ok || other.class != tiny.class {
		t.Fatal("parsed object and object literal did not share a class")
	}

	if err := parsed.Set("c", 5); err != nil {
		t.Fatal(err)
	}
	if parsed.self != tiny {
		t.Fatal("adding a third data property should keep the tinyObject")
	}
	if err := parsed.Set("0", 42); err != nil {
		t.Fatal(err)
	}
	if _, ok := parsed.self.(*baseObject); !ok || parsed.Get("c").ToInteger() != 5 {
		t.Fatal("adding an index should preserve properties on a baseObject")
	}

	wide := vm.parseJSON(asciiString(`{"a":1,"b":2,"c":3,"d":4,"e":5,"f":6,"g":7,"h":8,"i":9,"a":10}`)).(*Object)
	if _, ok := wide.self.(*baseObject); !ok || wide.Get("a").ToInteger() != 10 || len(wide.Keys()) != 9 {
		t.Fatal("wide object did not preserve the last value of a duplicate key")
	}
}

func TestJSONParsedObjectMutationSemantics(t *testing.T) {
	const script = `
	function assert(value, message) {
		if (!value) throw new Error(message);
	}

	let ordered = JSON.parse('{"z":0,"10":10,"2":2,"a":1,"2":22}');
	assert(Object.keys(ordered).join(",") === "2,10,z,a", "property order");
	assert(ordered[2] === 22, "duplicate key value");
	let descriptor = Object.getOwnPropertyDescriptor(ordered, "a");
	assert(descriptor.writable && descriptor.enumerable && descriptor.configurable, "descriptor defaults");

	ordered.a = 7;
	Object.defineProperty(ordered, "hidden", {value: 8});
	Object.defineProperty(ordered, "computed", {
		get() { return this.a + 1; }, enumerable: true, configurable: true
	});
	delete ordered.z;
	Object.setPrototypeOf(ordered, {inherited: 9});
	assert(ordered.a === 7 && ordered.computed === 8 && ordered.inherited === 9, "materialized reads");
	assert(Object.keys(ordered).join(",") === "2,10,a,computed", "materialized enumeration");
	assert(!Object.prototype.hasOwnProperty.call(ordered, "z"), "materialized delete");

	let revived = JSON.parse('{"keep":1,"drop":2,"nested":{"value":3}}', function(key, value) {
		if (key === "drop") return undefined;
		if (typeof value === "number") return value * 2;
		return value;
	});
	assert(revived.keep === 2 && !("drop" in revived) && revived.nested.value === 6, "reviver");

	let parsedPrototype = JSON.parse('{"x":1}');
	let child = Object.create(parsedPrototype);
	child.x = 2;
	assert(child.x === 2 && parsedPrototype.x === 1, "prototype assignment");
	assert(Object.prototype.hasOwnProperty.call(child, "x"), "receiver property");
	Object.freeze(parsedPrototype);
	assert(Object.isFrozen(parsedPrototype), "freeze");

	let changing = JSON.parse('{"a":{"x":1},"b":2,"c":3}');
	changing.a.toJSON = function(key) {
		assert(key === "a", "toJSON key");
		delete changing.b;
		changing.c = 4;
		changing.d = 5;
		return "A";
	};
	assert(JSON.stringify(changing) === '{"a":"A","c":4}', "stringify mutation snapshot");

	let replacement = JSON.parse('{"a":1,"b":2,"c":3}');
	let replaced = JSON.stringify(replacement, function(key, value) {
		if (key === "a") {
			delete this.b;
			this.c = 9;
			this.d = 10;
		}
		return value;
	});
	assert(replaced === '{"a":1,"c":9}', "replacer mutation snapshot");

	// Replacing the last property can change a tiny object's class without
	// changing its size. The original name now resolves on the prototype.
	let small = JSON.parse('{"a":1,"b":2}');
	Object.setPrototypeOf(small, {b: 3});
	let changed = JSON.stringify(small, function(key, value) {
		if (key === "a") {
			delete this.b;
			this.c = 4;
		}
		return value;
	});
	assert(changed === '{"a":1,"b":3}', "last property replaced during stringify");

	let indexed = JSON.parse('{"0":0,"a":1,"b":2,"c":3}');
	Object.defineProperty(indexed, "b", {enumerable: false});
	Object.defineProperty(indexed, "a", {
		get() {
			Object.defineProperty(this, "b", {enumerable: true});
			Object.defineProperty(this, "c", {enumerable: false, value: 4});
			return 1;
		}
	});
	assert(JSON.stringify(indexed) === '{"0":0,"a":1,"c":4}', "enumerability snapshot");

	let iterated = JSON.parse('{"a":1,"b":2,"c":3}');
	let seen = [];
	for (let key in iterated) {
		seen.push(key);
		if (key === "a") {
			delete iterated.b;
			iterated.d = 4;
		}
	}
	assert(seen.join(",") === "a,c", "iteration mutation snapshot");

	let shortened = JSON.parse('{"a":1,"b":2}');
	seen = [];
	for (let key in shortened) {
		seen.push(key);
		delete shortened.b;
	}
	assert(seen.join(",") === "a", "iteration after deleting the last property");

	let spaced = JSON.stringify({a: {}, b: {c: 1}}, null, 2);
	assert(spaced === '{\n  "a": {},\n  "b": {\n    "c": 1\n  }\n}', "empty object indentation");

	let scoped = JSON.parse('{"a": 42}');
	with (scoped) {
		assert(a === 42, "with own property lookup");
		assert(toString === Object.prototype.toString, "with inherited property lookup");
	}
	`
	testScript(script, _undefined, t)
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
	b.ReportAllocs()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		stringify(nil, o)
	}
}

var jsonFixtures = []string{
	"medium.json", "medium-10x.json", "medium-100x.json",
	"unicode.json", "numbers.json", "strings.json",
}

func loadJSONFixture(b *testing.B, name string) string {
	b.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "json", name))
	if err != nil {
		b.Fatal(err)
	}
	return string(data)
}

func BenchmarkJSONParseFixture(b *testing.B) {
	for _, name := range jsonFixtures {
		b.Run(name, func(b *testing.B) {
			data := loadJSONFixture(b, name)
			vm := New()
			parse, _ := AssertFunction(vm.Get("JSON").(*Object).Get("parse"))
			arg := vm.ToValue(data)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := parse(nil, arg); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Unlike vm.ToValue with a Go string, this supplies native UTF-16 input.
func BenchmarkJSONParseUTF16(b *testing.B) {
	arg := newStringValue(loadJSONFixture(b, "unicode.json"))
	vm := New()
	parse, _ := AssertFunction(vm.Get("JSON").(*Object).Get("parse"))
	b.SetBytes(2 * int64(arg.Length()))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parse(nil, arg); err != nil {
			b.Fatal(err)
		}
	}
}

// TestJSONParseRetainedMemory reports the heap retained by a parsed fixture.
// Run with -v.
func TestJSONParseRetainedMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping memory measurement in short mode")
	}
	for _, name := range jsonFixtures {
		data, err := os.ReadFile(filepath.Join("testdata", "json", name))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				t.Skip("generate JSON fixtures with go run ./testdata/json/gen.go")
			}
			t.Fatal(err)
		}
		vm := New()
		parse, _ := AssertFunction(vm.Get("JSON").(*Object).Get("parse"))
		arg := vm.ToValue(string(data))
		var m1, m2 goruntime.MemStats
		goruntime.GC()
		goruntime.ReadMemStats(&m1)
		v, err := parse(nil, arg)
		if err != nil {
			t.Fatal(err)
		}
		goruntime.GC()
		goruntime.ReadMemStats(&m2)
		t.Logf("%-16s input %7.1f KB, retained %8.1f KB", name, float64(len(data))/1024, float64(m2.HeapAlloc-m1.HeapAlloc)/1024)
		goruntime.KeepAlive(v)
	}
}

func BenchmarkJSONStringifyFixture(b *testing.B) {
	for _, name := range jsonFixtures {
		b.Run(name, func(b *testing.B) {
			data := loadJSONFixture(b, name)
			vm := New()
			jsonObj := vm.Get("JSON").(*Object)
			parse, _ := AssertFunction(jsonObj.Get("parse"))
			stringify, _ := AssertFunction(jsonObj.Get("stringify"))
			parsed, err := parse(nil, vm.ToValue(data))
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := stringify(nil, parsed); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
