package goja

import (
	"testing"
)

func TestGoSliceBasic(t *testing.T) {
	const SCRIPT = `
	var sum = 0;
	for (var i = 0; i < a.length; i++) {
		sum += a[i];
	}
	sum;
	`
	r := New()
	r.Set("a", []interface{}{1, 2, 3, 4})
	v, err := r.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	if i := v.ToInteger(); i != 10 {
		t.Fatalf("Expected 10, got: %d", i)
	}
}

func TestGoSliceIn(t *testing.T) {
	const SCRIPT = `
	var idx = "";
	for (var i in a) {
		idx += i;
	}
	idx;
	`
	r := New()
	r.Set("a", []interface{}{1, 2, 3, 4})
	v, err := r.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	if i := v.String(); i != "0123" {
		t.Fatalf("Expected '0123', got: '%s'", i)
	}
}

func TestGoSliceExpand(t *testing.T) {
	const SCRIPT = `
	var l = a.length;
	for (var i = 0; i < l; i++) {
		a[l + i] = a[i] * 2;
	}

	var sum = 0;
	for (var i = 0; i < a.length; i++) {
		sum += a[i];
	}
	sum;
	`
	r := New()
	a := []interface{}{int64(1), int64(2), int64(3), int64(4)}
	r.Set("a", &a)
	v, err := r.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	sum := int64(0)
	for _, v := range a {
		sum += v.(int64)
	}
	if i := v.ToInteger(); i != sum {
		t.Fatalf("Expected %d, got: %d", sum, i)
	}
}

func TestGoSliceProtoMethod(t *testing.T) {
	const SCRIPT = `
	a.join(",")
	`

	r := New()
	a := []interface{}{1, 2, 3, 4}
	r.Set("a", a)
	ret, err := r.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	if s := ret.String(); s != "1,2,3,4" {
		t.Fatalf("Unexpected result: '%s'", s)
	}
}

func TestGoSliceSetLength(t *testing.T) {
	r := New()
	a := []interface{}{1, 2, 3, 4}
	r.Set("a", &a)
	_, err := r.RunString(`
	'use strict';
	a.length = 3;
	if (a.length !== 3) {
		throw new Error("length="+a.length);
	}
	if (a[3] !== undefined) {
		throw new Error("a[3](1)="+a[3]);
	}
	a.length = 5;
	if (a.length !== 5) {
		throw new Error("length="+a.length);
	}
	if (a[3] !== null) {
		throw new Error("a[3](2)="+a[3]);
	}
	if (a[4] !== null) {
		throw new Error("a[4]="+a[4]);
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGoSliceProto(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	r.Set("a", &a)
	r.testScriptWithTestLib(`
	var proto = [,2,,4];
	Object.setPrototypeOf(a, proto);
	assert.sameValue(a[1], null, "a[1]");
	assert.sameValue(a[3], 4, "a[3]");
	var desc = Object.getOwnPropertyDescriptor(a, "1");
	assert.sameValue(desc.value, null, "desc.value");
	assert(desc.writable, "writable");
	assert(desc.enumerable, "enumerable");
	assert(!desc.configurable, "configurable");
	var v5;
	Object.defineProperty(proto, "5", {
		set: function(v) {
			v5 = v;
		}
	});
	a[5] = "test";
	assert.sameValue(v5, "test", "v5");
	`, _undefined, t)
}

func TestGoSliceProtoProto(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	proto := []interface{}{1, 2, 3, 4}
	r.Set("a", &a)
	r.Set("proto", proto)
	_, err := r.RunString(`
	"use strict";
	var protoproto = Object.create(null);
	Object.defineProperty(protoproto, "3", {
		value: 42
	});
	Object.setPrototypeOf(proto, protoproto);
	Object.setPrototypeOf(a, proto);
	a[3] = 11;
	if (a[3] !== 11) {
		throw new Error("a[3]=" + a[3]);
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGoSliceDelete(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	r.Set("a", a)
	v, err := r.RunString(`
	delete a[0] && delete a[1] && delete a[3];
	`)
	if err != nil {
		t.Fatal(err)
	}
	if v != valueTrue {
		t.Fatalf("not true: %v", v)
	}
}

func TestGoSlicePop(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	r.Set("a", &a)
	v, err := r.RunString(`
	a.pop()
	`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.SameAs(intToValue(3)) {
		t.Fatal(v)
	}
}

func TestGoSlicePopNoPtr(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	r.Set("a", a)
	v, err := r.RunString(`
	a.pop()
	`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.SameAs(intToValue(3)) {
		t.Fatal(v)
	}
}

func TestGoSliceShift(t *testing.T) {
	r := New()
	a := []interface{}{1, nil, 3}
	r.Set("a", &a)
	v, err := r.RunString(`
	a.shift()
	`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.SameAs(intToValue(1)) {
		t.Fatal(v)
	}
}

func TestGoSliceLengthProperty(t *testing.T) {
	vm := New()
	vm.Set("s", []interface{}{2, 3, 4})
	_, err := vm.RunString(`
	if (!s.hasOwnProperty("length")) {
		throw new Error("hasOwnProperty() returned false");
	}
	let desc = Object.getOwnPropertyDescriptor(s, "length");
	if (desc.value !== 3 || !desc.writable || desc.enumerable || desc.configurable) {
		throw new Error("incorrect property descriptor: " + JSON.stringify(desc));
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGoSliceSort(t *testing.T) {
	vm := New()
	s := []interface{}{4, 2, 3}
	vm.Set("s", &s)
	_, err := vm.RunString(`s.sort()`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 3 {
		t.Fatalf("len: %d", len(s))
	}
	if s[0] != 2 || s[1] != 3 || s[2] != 4 {
		t.Fatalf("val: %v", s)
	}
}

func TestGoSliceShrinkWhileSorting(t *testing.T) {
	vm := New()
	s := []interface{}{4, 2, 3}
	vm.Set("s", &s)
	_, err := vm.RunString(`s.sort((x, y) => { s.length = 1; return x - y; })`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 1 || s[0] != 4 {
		t.Fatalf("val: %v", s)
	}
}

func TestGoSliceToString(t *testing.T) {
	vm := New()
	s := []interface{}{4, 2, 3}
	vm.Set("s", &s)
	res, err := vm.RunString("`${s}`")
	if err != nil {
		t.Fatal(err)
	}
	if exp := res.Export(); exp != "4,2,3" {
		t.Fatal(exp)
	}
}

func TestGoSliceExternalLenUpdate(t *testing.T) {
	data := &[]interface{}{1}

	vm := New()
	vm.Set("data", data)
	vm.Set("append", func(a *[]interface{}, v int) {
		if a != data {
			panic(vm.NewTypeError("a != data"))
		}
		*a = append(*a, v)
	})

	vm.testScriptWithTestLib(`
		assert.sameValue(data.length, 1);

        // modify with js
        data.push(1);
		assert.sameValue(data.length, 2);

        // modify with go
        append(data, 2);
		assert.sameValue(data.length, 3);
    `, _undefined, t)
}

func TestGoSliceDefinePropertyWithoutValue(t *testing.T) {
	vm := New()
	vm.Set("o", []any{0, 42})
	vm.testScriptWithTestLib(`
	Object.defineProperty(o, "1", {enumerable: true});
	assert.sameValue(o[1], 42, "string key");
	Object.defineProperty(o, 1, {writable: true});
	assert.sameValue(o[1], 42, "integer key");
	assert(Reflect.defineProperty(o, 1, {}));
	assert.sameValue(o[1], 42, "empty descriptor");
	Object.defineProperty(o, 2, {writable: true});
	assert.sameValue(o.length, 3, "new property");
	Object.seal(o);
	assert.sameValue(o[1], 42, "seal");
	`, _undefined, t)
}

func TestGoSliceNonWritableLengthAndNonExtensible(t *testing.T) {
	t.Run("non-writable length", func(t *testing.T) {
		vm := New()
		s := []any{1, 2}
		vm.Set("s", &s)
		vm.testScriptWithTestLib(`
		Object.defineProperty(s, "length", { writable: false });

		let touched = false;
		assert.throws(TypeError, () => {
			"use strict";
			s.length = { valueOf() { touched = true; return 1; } };
		});
		assert.sameValue(touched, false, "valueOf must not run when length is not writable");
		assert.sameValue(s.length, 2, "length unchanged after strict shrink");

		assert.sameValue(Reflect.set(s, "length", 1), false, "Reflect.set shrink");
		assert.sameValue(Reflect.set(s, "length", 5), false, "Reflect.set grow");
		assert.sameValue(Reflect.defineProperty(s, "length", { value: 1 }), false, "redefine shrink");
		assert.sameValue(Reflect.defineProperty(s, "length", { value: 5 }), false, "redefine grow");
		assert.sameValue(Reflect.defineProperty(s, "length", { value: 2 }), true, "redefine same length");

		assert.throws(TypeError, () => { "use strict"; s[2] = 3; });
		assert.throws(TypeError, () => { "use strict"; s["3"] = 4; });
		assert.throws(TypeError, () => { "use strict"; s.push(3); });
		assert.sameValue(Reflect.defineProperty(s, 2, { value: 3 }), false, "defineProperty idx");
		assert.sameValue(Reflect.defineProperty(s, "3", { value: 4 }), false, "defineProperty str");
		assert.sameValue(s.length, 2, "length still 2");

		// Existing elements remain writable.
		s[1] = 20;
		assert.sameValue(s[1], 20, "existing element updated");
		`, _undefined, t)
		if len(s) != 2 || s[0] != 1 || s[1] != int64(20) {
			t.Fatalf("unexpected slice state: %v", s)
		}
	})

	t.Run("non-extensible", func(t *testing.T) {
		vm := New()
		s := []any{1, 2}
		vm.Set("s", &s)
		vm.testScriptWithTestLib(`
		Object.preventExtensions(s);

		assert.throws(TypeError, () => { "use strict"; s[2] = 3; });
		assert.throws(TypeError, () => { "use strict"; s["3"] = 4; });
		assert.throws(TypeError, () => { "use strict"; s.push(3); });
		assert.throws(TypeError, () => { "use strict"; s.length = 5; });
		assert.sameValue(Reflect.defineProperty(s, 2, { value: 3 }), false, "defineProperty idx");
		assert.sameValue(Reflect.defineProperty(s, "3", { value: 4 }), false, "defineProperty str");
		assert.sameValue(Reflect.defineProperty(s, "length", { value: 5 }), false, "redefine grow");
		assert.sameValue(s.length, 2, "length unchanged");

		// Updating an existing element and shrinking still succeed.
		s[0] = 10;
		assert.sameValue(s[0], 10, "existing element updated");
		s.length = 1;
		assert.sameValue(s.length, 1, "shrink allowed");
		`, _undefined, t)
		if len(s) != 1 || s[0] != int64(10) {
			t.Fatalf("unexpected slice state: %v", s)
		}
	})
}
