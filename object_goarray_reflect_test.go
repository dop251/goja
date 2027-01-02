package goja

import (
	"testing"
	"time"
)

func TestGoReflectArray(t *testing.T) {
	vm := New()
	vm.Set("a", [...]int{1, 2, 3})
	_, err := vm.RunString(`
	if (!Array.isArray(a)) {
		throw new Error("isArray() returned false");
	}
	if (a[0] !== 1 || a[1] !== 2 || a[2] !== 3) {
		throw new Error("Array contents is incorrect");
	}
	if (!a.hasOwnProperty("length")) {
		throw new Error("hasOwnProperty() returned false");
	}
	let desc = Object.getOwnPropertyDescriptor(a, "length");
	if (desc.value !== 3 || desc.writable || desc.enumerable || desc.configurable) {
		throw new Error("incorrect property descriptor: " + JSON.stringify(desc));
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGoReflectArrayOutOfRange(t *testing.T) {
	vm := New()
	arr := [2]int{1, 2}
	vm.Set("a", &arr)
	vm.testScriptWithTestLib(`
	a[2] = 3;
	a["3"] = 3;
	assert.sameValue(a[2], undefined);
	assert.sameValue(Reflect.set(a, 2, 3), false);
	assert.sameValue(Reflect.defineProperty(a, 2, {value: 3}), false);
	assert.sameValue(Reflect.defineProperty(a, "2", {value: 3}), false);
	assert.throws(TypeError, () => {"use strict"; a[2] = 3});
	assert.throws(TypeError, () => Object.defineProperty(a, 2, {value: 3}));
	assert.throws(TypeError, () => Array.prototype.push.call(a, 3));
	assert.throws(TypeError, () => Array.prototype.unshift.call(a, 3));
	assert.sameValue(a.length, 2);
	`, _undefined, t)
}

func TestGoReflectArraySort(t *testing.T) {
	vm := New()
	vm.Set("a", [...]int{3, 1, 2})
	v, err := vm.RunString(`
		a.sort();
		if (a[0] !== 1 || a[1] !== 2 || a[2] !== 3) {
			throw new Error(a.toString());
		}
		a;
	`)
	if err != nil {
		t.Fatal(err)
	}
	res := v.Export()
	if a, ok := res.([3]int); ok {
		if a[0] != 1 || a[1] != 2 || a[2] != 3 {
			t.Fatal(a)
		}
	} else {
		t.Fatalf("Wrong type: %T", res)
	}
}

func TestGoReflectArrayCopyOnChange(t *testing.T) {
	vm := New()

	v, err := vm.RunString(`
	a => {
		let tmp = a[0];
		if (tmp !== a[0]) {
			throw new Error("tmp !== a[0]");
		}

		a[0] = a[1];
		if (tmp === a[0]) {
			throw new Error("tmp === a[0]");
		}
		if (tmp.Test !== "1") {
			throw new Error("tmp.Test: " + tmp.Test + " (" + typeof tmp.Test + ")");
		}
		if (a[0].Test !== "2") {
			throw new Error("a[0].Test: " + a[0].Test);
		}

		a[0].Test = "3";
		if (a[0].Test !== "3") {
			throw new Error("a[0].Test (1): " + a[0].Test);
		}

		tmp = a[0];
		tmp.Test = "4";
		if (a[0].Test !== "4") {
			throw new Error("a[0].Test (2): " + a[0].Test);
		}

		delete a[0];
		if (a[0] && a[0].Test !== "") {
			throw new Error("a[0].Test (3): " + a[0].Test);
		}
		if (tmp.Test !== "4") {
			throw new Error("tmp.Test (1): " + tmp.Test);
		}

		a[1] = tmp;
		if (a[1].Test !== "4") {
			throw new Error("a[1].Test: " + a[1].Test);
		}

        // grow
		tmp = a[1];
		a.push(null);
		if (a.length !== 3) {
			throw new Error("a.length after push: " + a.length);
		}

		tmp.Test = "5";
		if (a[1].Test !== "5") {
			throw new Error("a[1].Test (1): " + a[1].Test);
		}

		// shrink
		a.length = 1;
		if (a.length !== 1) {
			throw new Error("a.length after shrink: " + a.length);
		}

		if (tmp.Test !== "5") {
			throw new Error("tmp.Test (shrink): " + tmp.Test);
		}
	}
	`)
	if err != nil {
		t.Fatal(err)
	}

	fn, ok := AssertFunction(v)
	if !ok {
		t.Fatal("Not a function")
	}

	t.Run("[]struct", func(t *testing.T) {
		a := []struct {
			Test string
		}{{"1"}, {"2"}}
		_, err := fn(nil, vm.ToValue(a))
		if err != nil {
			t.Fatal(err)
		}
		if a[0].Test != "" {
			t.Fatalf("a[0]: %#v", a[0])
		}

		if a[1].Test != "4" {
			t.Fatalf("a0[1]: %#v", a[1])
		}
	})

	// The copy-on-change mechanism doesn't apply to the types below because the contained values are references.
	// These tests are here for completeness and to prove that the behaviour is consistent.

	t.Run("[]I", func(t *testing.T) {
		type I interface {
			Get() string
		}

		a := []I{&testGoReflectMethod_O{Test: "1"}, &testGoReflectMethod_O{Test: "2"}}

		_, err = fn(nil, vm.ToValue(a))
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("[]interface{}", func(t *testing.T) {
		a := []interface{}{&testGoReflectMethod_O{Test: "1"}, &testGoReflectMethod_O{Test: "2"}}

		_, err = fn(nil, vm.ToValue(a))
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestCopyOnChangeReflectSlice(t *testing.T) {
	vm := New()
	v, err := vm.RunString(`
	s => {
		s.A.push(1);
		if (s.A.length !== 1) {
			throw new Error("s.A.length: " + s.A.length);
		}
		if (s.A[0] !== 1) {
			throw new Error("s.A[0]: " + s.A[0]);
		}
		let tmp = s.A;
		if (tmp !== s.A) {
			throw new Error("tmp !== s.A");
		}
		s.A = [2];
		if (tmp === s.A) {
			throw new Error("tmp === s.A");
		}
		if (tmp[0] !== 1) {
			throw new Error("tmp[0]: " + tmp[0]);
		}
		if (s.A[0] !== 2) {
			throw new Error("s.A[0] (1): " + s.A[0]);
		}
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
	fn, ok := AssertFunction(v)
	if !ok {
		t.Fatal("Not a function")
	}

	t.Run("[]int", func(t *testing.T) {
		type S struct {
			A []int
		}
		var s S
		_, err := fn(nil, vm.ToValue(&s))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.A) != 1 {
			t.Fatal(s)
		}
		if s.A[0] != 2 {
			t.Fatal(s.A)
		}
	})

	t.Run("[]interface{}", func(t *testing.T) {
		type S struct {
			A []interface{}
		}
		var s S
		_, err := fn(nil, vm.ToValue(&s))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.A) != 1 {
			t.Fatal(s)
		}
		if s.A[0] != int64(2) {
			t.Fatal(s.A)
		}
	})
}

func TestCopyOnChangeSort(t *testing.T) {
	a := []struct {
		Test string
	}{{"2"}, {"1"}}

	vm := New()
	vm.Set("a", &a)

	_, err := vm.RunString(`
		let a0 = a[0];
		let a1 = a[1];
		a.sort((a, b) => a.Test.localeCompare(b.Test));
		if (a[0].Test !== "1") {
			throw new Error("a[0]: " + a[0]);
		}
		if (a[1].Test !== "2") {
			throw new Error("a[1]: " + a[1]);
		}
		if (a0 !== a[1]) {
			throw new Error("a0 !== a[1]");
		}
		if (a1 !== a[0]) {
			throw new Error("a1 !== a[0]");
		}
	`)
	if err != nil {
		t.Fatal(err)
	}

	if a[0].Test != "1" || a[1].Test != "2" {
		t.Fatal(a)
	}
}

type testStringerArray [8]byte

func (a testStringerArray) String() string {
	return "X"
}

func TestReflectArrayToString(t *testing.T) {
	vm := New()
	var a testStringerArray
	vm.Set("a", &a)
	res, err := vm.RunString("`${a}`")
	if err != nil {
		t.Fatal(err)
	}
	if exp := res.Export(); exp != "X" {
		t.Fatal(exp)
	}

	var a1 [2]byte
	vm.Set("a", &a1)
	res, err = vm.RunString("`${a}`")
	if err != nil {
		t.Fatal(err)
	}
	if exp := res.Export(); exp != "0,0" {
		t.Fatal(exp)
	}
}

func TestGoSliceOfReferencesMove(t *testing.T) {
	type item struct {
		X int
	}
	newRuntime := func() (vm *Runtime, items []*item, durations []time.Duration, maps []map[string]int, funcs []func() int) {
		items = []*item{{1}, {2}, {3}}
		durations = []time.Duration{1, 2, 3}
		maps = []map[string]int{{"X": 1}, {"X": 2}, {"X": 3}}
		funcs = []func() int{func() int { return 1 }, func() int { return 2 }, func() int { return 3 }}
		vm = New()
		vm.Set("items", &items)
		vm.Set("durations", &durations)
		vm.Set("maps", &maps)
		vm.Set("funcs", &funcs)
		return
	}

	t.Run("reverse", func(t *testing.T) {
		vm, items, durations, maps, _ := newRuntime()
		vm.testScriptWithTestLib(`
		funcs.reverse();
		assert(compareArray(funcs.map(f => f()), [3, 2, 1]));
		[items, durations, maps].forEach(a => a.reverse());
		`, _undefined, t)
		for i := range 3 {
			if want := 3 - i; items[i].X != want || durations[i] != time.Duration(want) || maps[i]["X"] != want {
				t.Fatal(i, items[i].X, durations[i], maps[i]["X"])
			}
		}
	})

	t.Run("shift and pop", func(t *testing.T) {
		vm, items, _, _, _ := newRuntime()
		first, last := items[0], items[2]
		vm.testScriptWithTestLib(`
		assert.sameValue(+durations.shift(), 1);
		assert.sameValue(+durations.pop(), 3);
		assert.sameValue(maps.shift().X, 1);
		assert.sameValue(maps.pop().X, 3);
		assert.sameValue(funcs.shift()(), 1);
		assert.sameValue(funcs.pop()(), 3);
		const first = items.shift(), last = items.pop();
		assert.sameValue(first.X, 1);
		assert.sameValue(last.X, 3);
		`, _undefined, t)
		// The values must also be exported to the original pointers
		if v := vm.Get("first").Export(); v != first {
			t.Fatal(v)
		}
		if v := vm.Get("last").Export(); v != last {
			t.Fatal(v)
		}
	})

	t.Run("assign", func(t *testing.T) {
		vm, items, _, _, _ := newRuntime()
		item0 := items[0]
		vm.testScriptWithTestLib(`
		var item = items[0], d = durations[0], m = maps[0], f = funcs[0];
		for (const a of [items, durations, maps, funcs]) {
			a[0] = a[1];
		}
		assert.sameValue(item.X, 1);
		assert.sameValue(+d, 1);
		assert.sameValue(m.X, 1);
		assert.sameValue(f(), 1);
		assert.sameValue(+durations[0], 2);
		`, _undefined, t)
		if v := vm.Get("item").Export(); v != item0 {
			t.Fatal(v)
		}
	})
}

func TestCopyOnChangeNested(t *testing.T) {
	type inner struct {
		X int
	}
	type outer struct {
		Inner inner
		Arr   [1]inner
		D     time.Duration
	}
	newOuter := func(i int) outer {
		return outer{Inner: inner{i}, Arr: [1]inner{{i}}, D: time.Duration(i)}
	}
	s := []outer{newOuter(1), newOuter(2), newOuter(3)}
	vm := New()
	vm.Set("s", s)
	vm.testScriptWithTestLib(`
	const first = s[0], inner = first.Inner, elt = first.Arr[0], d = first.D;
	s.sort((a, b) => b.Inner.X - a.Inner.X);
	assert(compareArray(s.map(o => o.Inner.X), [3, 2, 1]), "Inner");
	assert(compareArray(s.map(o => o.Arr[0].X), [3, 2, 1]), "Arr");
	assert(compareArray(s.map(o => +o.D), [3, 2, 1]), "D");
	const check = (msg) => {
		assert.sameValue(first.Inner.X, 1, msg);
		assert.sameValue(inner.X, 1, msg);
		assert.sameValue(elt.X, 1, msg);
		assert.sameValue(+d, 1, msg);
	}
	check("sort");
	inner.X = 4;
	assert.sameValue(s[2].Inner.X, 4, "still a reference");
	inner.X = 1;
	s[2] = s[0];
	check("replaced");
	`, _undefined, t)
}

func TestGoReflectArrayDefinePropertyWithoutValue(t *testing.T) {
	vm := New()
	vm.Set("o", &[2]int{0, 42})
	vm.testScriptWithTestLib(`
	Object.defineProperty(o, "1", {enumerable: true});
	assert.sameValue(o[1], 42, "string key");
	Object.defineProperty(o, 1, {writable: true});
	assert.sameValue(o[1], 42, "integer key");
	assert(Reflect.defineProperty(o, 1, {}));
	assert.sameValue(o[1], 42, "empty descriptor");
	Object.seal(o);
	assert.sameValue(o[1], 42, "seal");
	`, _undefined, t)
}
