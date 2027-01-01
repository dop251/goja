package goja

import (
	"testing"
)

func TestArrayProtoProp(t *testing.T) {
	const SCRIPT = `
	Object.defineProperty(Array.prototype, '0', {value: 42, configurable: true, writable: false})
	var a = []
	a[0] = 1
	a[0]
	`

	testScript(SCRIPT, valueInt(42), t)
}

func TestArrayDelete(t *testing.T) {
	const SCRIPT = `
	var a = [1, 2];
	var deleted = delete a[0];
	var undef = a[0] === undefined;
	var len = a.length;

	deleted && undef && len === 2;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArrayDeleteNonexisting(t *testing.T) {
	const SCRIPT = `
	Array.prototype[0] = 42;
	var a = [];
	delete a[0] && a[0] === 42;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArraySetLength(t *testing.T) {
	const SCRIPT = `
	var a = [1, 2];
	var assert0 = a.length == 2;
	a.length = "1";
	a.length = 1.0;
	a.length = 1;
	var assert1 = a.length == 1;
	a.length = 2;
	var assert2 = a.length == 2;
	assert0 && assert1 && assert2 && a[1] === undefined;

	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArrayReverseNonOptimisable(t *testing.T) {
	const SCRIPT = `
	var a = [];
	Object.defineProperty(a, "0", {get: function() {return 42}, set: function(v) {Object.defineProperty(a, "0", {value: v + 1, writable: true, configurable: true})}, configurable: true})
	a[1] = 43;
	a.reverse();

	a.length === 2 && a[0] === 44 && a[1] === 42;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArrayPushNonOptimisable(t *testing.T) {
	const SCRIPT = `
	Object.defineProperty(Object.prototype, "0", {value: 42});
	var a = [];
	var thrown = false;
	try {
		a.push(1);
	} catch (e) {
		thrown = e instanceof TypeError;
	}
	thrown;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArraySetLengthWithPropItems(t *testing.T) {
	const SCRIPT = `
	var a = [1,2,3,4];
	var thrown = false;

	Object.defineProperty(a, "2", {value: 42, configurable: false, writable: false});
	try {
		Object.defineProperty(a, "length", {value: 0, writable: false});
	} catch (e) {
		thrown = e instanceof TypeError;
	}
	thrown && a.length === 3;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestArrayFrom(t *testing.T) {
	const SCRIPT = `
	function checkDestHoles(dest, prefix) {
		assert(dest !== source, prefix + ": dest !== source");
		assert.sameValue(dest.length, 3, prefix + ": dest.length");
		assert.sameValue(dest[0], 1, prefix + ": [0]");
		assert.sameValue(dest[1], undefined, prefix + ": [1]");
		assert(dest.hasOwnProperty("1"), prefix + ': hasOwnProperty("1")');
		assert.sameValue(dest[2], 3, prefix + ": [2]");
	}

	function checkDest(dest, prefix) {
		assert(dest !== source, prefix + ": dest !== source");
		assert.sameValue(dest.length, 3, prefix + ": dest.length");
		assert.sameValue(dest[0], 1, prefix + ": [0]");
		assert.sameValue(dest[1], 2, prefix + ": [1]");
		assert.sameValue(dest[2], 3, prefix + ": [2]");
	}

	var source = [1,2,3];
	var srcHoles = [1,,3];

	checkDest(Array.from(source), "std source/std dest");
	checkDestHoles(Array.from(srcHoles), "std source (holes)/std dest");

	function Iter() {
		this.idx = 0;
	}
	Iter.prototype.next = function() {
		if (this.idx < source.length) {
			return {value: source[this.idx++]};
		} else {
			return {done: true};
		}
	}

	var src = {};
	src[Symbol.iterator] = function() {
		return new Iter();
	}
	checkDest(Array.from(src), "iter src/std dest");

	src = {0: 1, 2: 3, length: 3};
	checkDestHoles(Array.from(src), "arrayLike src/std dest");

	function A() {}
	A.from = Array.from;

	checkDest(A.from(source), "std src/cust dest");
	checkDestHoles(A.from(srcHoles), "std src (holes)/cust dest");
	checkDestHoles(A.from(src), "arrayLike src/cust dest");

	function T2() {
	  Object.defineProperty(this, 0, {
		configurable: false,
		writable: true,
		enumerable: true
	  });
	}

	assert.throws(TypeError, function() {
		Array.from.call(T2, source);
	});

	`

	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayFromAsyncIteratorBeforeConstructor(t *testing.T) {
	const SCRIPT = `
		const calls = [];
		function C() { calls.push("construct"); }
		for (const key of [Symbol.iterator, Symbol.asyncIterator]) {
			Array.fromAsync.call(C, {
				[key]() {
					calls.push("iterate");
					return { next() { return { done: true }; } };
				}
			});
		}
		calls.join();
	`
	testScript(SCRIPT, asciiString("iterate,construct,iterate,construct"), t)
}

func TestArrayFromAsyncClose(t *testing.T) {
	const SCRIPT = `
		const mapperError = new Error("mapper");
		let rejectClose, caught;
		const iter = {
			[Symbol.asyncIterator]() { return this; },
			next() { return { value: 1, done: false }; },
			return() { return new Promise((_, reject) => { rejectClose = reject; }); }
		};
		Array.fromAsync(iter, () => { throw mapperError; }).catch(e => { caught = e; });
		undefined;
	`
	r := New()
	r.testScript(SCRIPT, _undefined, t)
	// The rejection must wait for return(), and its error must not replace the mapper error.
	if !IsUndefined(r.Get("caught")) {
		t.Fatal("rejected before return() settled")
	}
	r.testScript(`rejectClose(new Error("close"));`, _undefined, t)
	if caught := r.Get("caught"); caught != r.Get("mapperError") {
		t.Fatal(caught)
	}
}

func TestArrayFromArrayLikeMaxLength(t *testing.T) {
	const SCRIPT = `
		class TestError extends Error {
		}

		var src = {
			length: 2**32,
			get 0() {
				throw new TestError("element read");
			},
		};
		assert.throws(RangeError, () => {
			Array.from(src);
		});
		assert.throws(RangeError, () => {
			Array.from(src, (v) => v);
		});
		assert.throws(RangeError, () => {
			Array.from.call({}, src);
		});
		src.length = 2**32 - 1;
		assert.throws(TestError, () => {
			Array.from(src);
		});
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayOf(t *testing.T) {
	const SCRIPT = `
	function T1() {
	  Object.preventExtensions(this);
	}
	
	assert.throws(TypeError, function() {
	  Array.of.call(T1, 'Bob');
	});

	function T2() {
	  Object.defineProperty(this, 0, {
		configurable: false,
		writable: true,
		enumerable: true
	  });
	}
	
	assert.throws(TypeError, function() {
	  Array.of.call(T2, 'Bob');
	})

	result = Array.of.call(undefined);
	assert(
	  result instanceof Array,
	  'this is not a constructor'
	);

	result = Array.of.call(Math.cos);
	assert(
	  result instanceof Array,
	  'this is a builtin function with no [[Construct]] slot'
	);

	`

	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestUnscopables(t *testing.T) {
	const SCRIPT = `
	var keys = [];
	var _length;
	with (Array.prototype) {
		_length = length;
		keys.push('something');
	}
	_length === 0 && keys.length === 1 && keys[0] === "something";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArraySort(t *testing.T) {
	const SCRIPT = `
	assert.throws(TypeError, function() {
		[1,2].sort(null);
	}, "null compare function");
	assert.throws(TypeError, function() {
		[1,2].sort({});
	}, "non-callable compare function");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySortNonStdArray(t *testing.T) {
	const SCRIPT = `
	const array = [undefined, 'c', /*hole*/, 'b', undefined, /*hole*/, 'a', 'd'];

	Object.defineProperty(array, '2', {
	  get() {
		array.pop();
		array.pop();
		return this.foo;
	  },
	  set(v) {
		this.foo = v;
	  }
	});

	array.sort();

	assert.sameValue(array[0], 'b');
	assert.sameValue(array[1], 'c');
	assert.sameValue(array[3], undefined);
	assert.sameValue(array[4], undefined);
	assert.sameValue('5' in array, false);
	assert.sameValue(array.hasOwnProperty('5'), false);
	assert.sameValue(array.length, 6);
	assert.sameValue(array.foo, undefined);

	assert.sameValue(array[2], undefined);
	assert.sameValue(array.length, 4);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayLikeSortMaxLength(t *testing.T) {
	const SCRIPT = `
		assert.throws(RangeError, () => {
			Array.prototype.sort.call({length: 2**53-1});
		});
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayConcat(t *testing.T) {
	const SCRIPT = `
	var concat = Array.prototype.concat;
	var array = [1, 2];
	var sparseArray = [1, , 2];
	var nonSpreadableArray = [1, 2];
	nonSpreadableArray[Symbol.isConcatSpreadable] = false;
	var arrayLike = { 0: 1, 1: 2, length: 2 };
	var spreadableArrayLike = { 0: 1, 1: 2, length: 2 };
	spreadableArrayLike[Symbol.isConcatSpreadable] = true;
	assert(looksNative(concat));
	assert(deepEqual(array.concat(), [1, 2]), '#1');
	assert(deepEqual(sparseArray.concat(), [1, , 2]), '#2');
	assert(deepEqual(nonSpreadableArray.concat(), [[1, 2]]), '#3');
	assert(deepEqual(concat.call(arrayLike), [{ 0: 1, 1: 2, length: 2 }]), '#4');
	assert(deepEqual(concat.call(spreadableArrayLike), [1, 2]), '#5');
	assert(deepEqual([].concat(array), [1, 2]), '#6');
	assert(deepEqual([].concat(sparseArray), [1, , 2]), '#7');
	assert(deepEqual([].concat(nonSpreadableArray), [[1, 2]]), '#8');
	assert(deepEqual([].concat(arrayLike), [{ 0: 1, 1: 2, length: 2 }]), '#9');
	assert(deepEqual([].concat(spreadableArrayLike), [1, 2]), '#10');
	assert(deepEqual(array.concat(sparseArray, nonSpreadableArray, arrayLike, spreadableArrayLike), [
	1, 2, 1, , 2, [1, 2], { 0: 1, 1: 2, length: 2 }, 1, 2,
	]), '#11');
	array = [];
	array.constructor = {};
	array.constructor[Symbol.species] = function () {
		return { foo: 1 };
	}
	assert.sameValue(array.concat().foo, 1, '@@species');
	`
	testScriptWithTestLibX(SCRIPT, _undefined, t)
}

func TestArrayFlat(t *testing.T) {
	const SCRIPT = `
	var array = [1, [2,3,[4,5,6]], [[[[7,8,9]]]]];
	assert(deepEqual(array.flat(), [1,2,3,[4,5,6],[[[7,8,9]]]]), '#1');
	assert(deepEqual(array.flat(1), [1,2,3,[4,5,6],[[[7,8,9]]]]), '#2');
	assert(deepEqual(array.flat(3), [1,2,3,4,5,6,[7,8,9]]), '#3');
	assert(deepEqual(array.flat(4), [1,2,3,4,5,6,7,8,9]), '#4');
	assert(deepEqual(array.flat(10), [1,2,3,4,5,6,7,8,9]), '#5');
	`
	testScriptWithTestLibX(SCRIPT, _undefined, t)
}

func TestArrayFlatMap(t *testing.T) {
	const SCRIPT = `
	var double = function(x) {
		if (isNaN(x)) {
			return x
		}
		return x * 2
	}
	var array = [1, [2,3,[4,5,6]], [[[[7,8,9]]]]];
	assert(deepEqual(array.flatMap(double), [2,2,3,[4,5,6],[[[7,8,9]]]]), '#1');
	`
	testScriptWithTestLibX(SCRIPT, _undefined, t)
}

func TestArrayProto(t *testing.T) {
	const SCRIPT = `
	const a = Array.prototype;
	a.push(1, 2, 3, 4, 5);
	assert.sameValue(a.length, 5);
	assert.sameValue(a[0], 1);
	a.length = 3;
	assert.sameValue(a.length, 3);
	assert(compareArray(a, [1, 2, 3]));
	a.shift();
	assert.sameValue(a.length, 2);
	assert(compareArray(a, [2, 3]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoOwnKeysLength(t *testing.T) {
	const SCRIPT = `
	assert(Reflect.ownKeys(Array.prototype).includes("length"), "Reflect.ownKeys");
	assert(Reflect.ownKeys(new Proxy(Array.prototype, {})).includes("length"), "Proxy without ownKeys trap");
	assert.sameValue(Reflect.ownKeys(Array.prototype).length, Object.getOwnPropertyNames(Array.prototype).length + Object.getOwnPropertySymbols(Array.prototype).length);
	Array.prototype[2] = 1;
	Array.prototype[0] = 1;
	assert(compareArray(Reflect.ownKeys(Array.prototype).slice(0, 3), ["0", "2", "length"]), "Reflect.ownKeys order");
	assert(compareArray(Object.getOwnPropertyNames(Array.prototype).slice(0, 3), ["0", "2", "length"]), "Object.getOwnPropertyNames order");
	assert(compareArray(Object.keys(Object.getOwnPropertyDescriptors(Array.prototype)).slice(0, 3), ["0", "2", "length"]), "Object.getOwnPropertyDescriptors order");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoOwnKeysLengthBeforeEnumeration(t *testing.T) {
	const SCRIPT = `
	Array.prototype[5] = 1;
	Array.prototype[0] = 1;
	let keys = Reflect.ownKeys(Array.prototype);
	assert.sameValue(keys.filter(k => k === "length").length, 1, "'length' must appear exactly once");
	assert(compareArray(keys.slice(0, 3), ["0", "5", "length"]), "index order");

	Object.defineProperty(Array.prototype, "0", {value: 2, configurable: true});
	keys = Reflect.ownKeys(Array.prototype);
	assert.sameValue(keys.filter(k => k === "0").length, 1, "redefined index must appear exactly once");
	assert(compareArray(keys.slice(0, 3), ["0", "5", "length"]), "index order after redefinition");

	Object.defineProperty(Array.prototype, "3", {value: 3, configurable: true});
	keys = Reflect.ownKeys(Array.prototype);
	assert.sameValue(keys.filter(k => k === "3").length, 1, "defined index must appear exactly once");
	assert(compareArray(keys.slice(0, 4), ["0", "3", "5", "length"]), "index order after definition");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoNonWritableLength(t *testing.T) {
	const SCRIPT = `
	Object.defineProperty(Array.prototype, "length", {writable: false});
	assert.throws(TypeError, () => {
		"use strict";
		Array.prototype[0] = 1;
	}, "strict assignment");
	Array.prototype[1] = 1;
	assert.sameValue(Reflect.set(Array.prototype, "2", 1), false, "Reflect.set");
	assert.throws(TypeError, () => {
		Object.defineProperty(Array.prototype, "3", {value: 1, configurable: true});
	}, "Object.defineProperty");
	assert.sameValue(Reflect.defineProperty(Array.prototype, "4", {value: 1, configurable: true}), false, "Reflect.defineProperty");
	for (let i = 0; i <= 4; i++) {
		assert.sameValue(Object.prototype.hasOwnProperty.call(Array.prototype, i), false, "property " + i);
	}
	assert.sameValue(Array.prototype.length, 0, "length");

	let setterValue;
	Object.defineProperty(Object.prototype, "5", {set(v) { setterValue = v; }, configurable: true});
	Array.prototype[5] = 42;
	assert.sameValue(setterValue, 42, "setter in the prototype chain is called");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoIndexSetterDoesNotChangeLength(t *testing.T) {
	const SCRIPT = `
	let setterValue;
	Object.defineProperty(Object.prototype, "10", {set(v) { setterValue = v; }, configurable: true});
	Array.prototype[10] = 1;
	assert.sameValue(setterValue, 1, "setter is called");
	assert.sameValue(Object.prototype.hasOwnProperty.call(Array.prototype, 10), false, "no own property");
	assert.sameValue(Array.prototype.length, 0, "length");
	Array.prototype[2] = 1;
	assert.sameValue(Array.prototype.length, 3, "length after adding a property");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayToSpliced(t *testing.T) {
	const SCRIPT = `
	const a = [1, 2, 3];
	a.push(4)
	assert(compareArray(a, [1, 2, 3, 4]));
	const b = a.toSpliced(2)
	assert(compareArray(a, [1, 2, 3, 4]));
	assert(compareArray(b, [1, 2]));
	a.push(5)
	const c = a.toSpliced(1, 2);
	assert(compareArray(a, [1, 2, 3, 4, 5]));
	assert(compareArray(c, [1, 4, 5]));
	assert(compareArray(a.toSpliced(4, 2, 'a', 'b'), [1, 2, 3, 4, 'a', 'b']));
	assert(compareArray(a, [1, 2, 3, 4, 5]));
	assert(compareArray(a.toSpliced(-2, 2), [1, 2, 3]));
	assert(compareArray(a, [1, 2, 3, 4, 5]));
	assert(compareArray(a.toSpliced(2, 10), [1, 2]));
	assert(compareArray(a, [1, 2, 3, 4, 5]));
	assert(compareArray(a.toSpliced(1, 0, 'a'), [1, 'a', 2, 3, 4, 5]));
	assert(compareArray(a, [1, 2, 3, 4, 5]));

	const d = [1, 2, 3];
	const start = { valueOf() { d.push(4); return 1; } };
	assert(compareArray(d.toSpliced(start, 0), [1, 2, 3]));

	const e = [1, 2, 3];
	const deleteCount = { valueOf() { e.push(4); return 1; } };
	assert(compareArray(e.toSpliced(1, deleteCount, 9), [1, 9, 3]));

	const f = [1, 2, 3];
	const update = { valueOf() { f[2] = 7; f.push(4); return 1; } };
	assert(compareArray(f.toSpliced(update, 1, 9), [1, 9, 7]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayIncludesNegativeZero(t *testing.T) {
	const SCRIPT = `
	assert.sameValue([-0].includes(0), true, "-0 element, +0 searched");
	assert.sameValue([-0].includes(-0), true, "-0 element, -0 searched");
	assert.sameValue([-0].includes(1), false, "-0 element, 1 searched");
	assert.sameValue([NaN].includes(NaN), true, "NaN");
	assert.sameValue(Array.prototype.includes.call({length: 1, 0: -0}, 0), true, "array-like");
	assert.sameValue(Array.prototype.includes.call({length: 1, 0: -0}, 1), false, "array-like, 1 searched");
	var z = -0;
	assert.sameValue([-z].includes(0), true, "+0 from negating -0");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestStdArrayWithNilProto(t *testing.T) {
	const SCRIPT = `
	const a = [1, 2, 3];
	Object.setPrototypeOf(a, null);
	Array.prototype.shift.call(a); // should not panic
	a.length;
	`
	testScript(SCRIPT, intToValue(2), t)
}

func TestArrayFindIndexWithHoles(t *testing.T) {
	const SCRIPT = `
	[,].findIndex(String);
	`
	testScript(SCRIPT, intToValue(0), t)
}

func TestArrayFindMethodsWithHoles(t *testing.T) {
	const SCRIPT = `
	assert.sameValue([,].find(String), undefined, "find(String)");
	assert.sameValue([,].find(() => true), undefined, "find(() => true)");
	assert.sameValue([,].find(Boolean), undefined, "find(Boolean)");
	assert.sameValue([,].find(Number), undefined, "find(Number)");
	assert.sameValue([,].find(eval), undefined, "find(eval)");
	assert.sameValue([,].find(String.fromCharCode), undefined, "find(String.fromCharCode)");

	assert.sameValue([,].findIndex(String), 0, "findIndex(String)");
	assert.sameValue([,].findIndex(Boolean), -1, "findIndex(Boolean)");
	assert.sameValue([,].findIndex(Number), -1, "findIndex(Number)");
	assert.sameValue([,].findIndex(eval), -1, "findIndex(eval)");
	assert.sameValue([,].findIndex(String.fromCharCode), 0, "findIndex(String.fromCharCode)");

	assert.sameValue([,].findLast(String), undefined, "findLast(String)");
	assert.sameValue([,].findLast(() => true), undefined, "findLast(() => true)");
	assert.sameValue([,].findLast(Boolean), undefined, "findLast(Boolean)");
	assert.sameValue([,].findLast(Number), undefined, "findLast(Number)");
	assert.sameValue([,].findLast(eval), undefined, "findLast(eval)");
	assert.sameValue([,].findLast(String.fromCharCode), undefined, "findLast(String.fromCharCode)");

	assert.sameValue([,].findLastIndex(String), 0, "findLastIndex(String)");
	assert.sameValue([,].findLastIndex(Boolean), -1, "findLastIndex(Boolean)");
	assert.sameValue([,].findLastIndex(Number), -1, "findLastIndex(Number)");
	assert.sameValue([,].findLastIndex(eval), -1, "findLastIndex(eval)");
	assert.sameValue([,].findLastIndex(String.fromCharCode), 0, "findLastIndex(String.fromCharCode)");

	// Returned value on holes must be undefined (not raw nil) when consumed by native callers.
	assert.sameValue([1].findIndex(Array.prototype.find.bind([,], () => true)), -1, "find return nil-safe");
	assert.sameValue([1].findIndex(Array.prototype.findLast.bind([,], () => true)), -1, "findLast return nil-safe");
	assert.sameValue([1].findIndex(Array.prototype.pop.bind([,])), -1, "pop return nil-safe");
	assert.sameValue([1].findIndex(Array.prototype.shift.bind([,])), -1, "shift return nil-safe");
	assert.sameValue([1].findIndex(Array.prototype.at.bind(new Proxy({length: 1}, {has: () => true}), 0)), -1, "at proxy return nil-safe");

	// Sparse array inheriting an indexed property from Object.prototype.
	Object.prototype[0] = "proto";
	try {
		assert.sameValue([,].find(Boolean), "proto", "find with proto");
		assert.sameValue([,].findIndex(x => x === "proto"), 0, "findIndex with proto");
		assert.sameValue([,].findLast(Boolean), "proto", "findLast with proto");
		assert.sameValue([,].findLastIndex(x => x === "proto"), 0, "findLastIndex with proto");
	} finally {
		delete Object.prototype[0];
	}
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySparseNativeReturnUndefined(t *testing.T) {
	vm := New()
	_, err := vm.RunString(`
	var alwaysTrue = () => true;
	var findFn = Array.prototype.find;
	var findLastFn = Array.prototype.findLast;
	var popFn = Array.prototype.pop;
	var shiftFn = Array.prototype.shift;
	var atFn = Array.prototype.at;
	`)
	if err != nil {
		t.Fatal(err)
	}
	alwaysTrue := vm.Get("alwaysTrue")
	for _, tc := range []struct {
		name     string
		receiver string
		fn       string
		args     []Value
	}{
		{"find", `[,]`, "findFn", []Value{alwaysTrue}},
		{"findLast", `[,]`, "findLastFn", []Value{alwaysTrue}},
		{"pop", `[,]`, "popFn", nil},
		{"shift", `[,]`, "shiftFn", nil},
		{"at proxy", `new Proxy({ length: 1 }, { has: () => true })`, "atFn", []Value{intToValue(0)}},
	} {
		recv, err := vm.RunString(tc.receiver)
		if err != nil {
			t.Fatal(err)
		}
		fn, ok := AssertFunction(vm.Get(tc.fn))
		if !ok {
			t.Fatalf("%s is not callable", tc.name)
		}
		res, err := fn(recv, tc.args...)
		if err != nil {
			t.Fatalf("%s returned error: %v", tc.name, err)
		}
		if !IsUndefined(res) {
			t.Fatalf("%s on hole returned %#v, want undefined", tc.name, res)
		}
	}
}

func TestArrayFromWithHoles(t *testing.T) {
	const SCRIPT = `
	assert(compareArray(Array.from({ length: 1 }, String), ["undefined"]));
	assert(compareArray(Array.from({ length: 1 }, Boolean), [false]));
	assert(Number.isNaN(Array.from({ length: 1 }, Number)[0]));
	assert(compareArray(Array.from({ length: 1 }, String.fromCharCode), ["\u0000\u0000"]));
	assert(compareArray(Array.from({ length: 1 }, String.prototype.concat.bind("a")), ["aundefined0"]));
	assert.throws(RangeError, function() {
		Array.from({ length: 1 }, String.fromCodePoint);
	});

	var fromEval = Array.from({ length: 1 }, eval);
	assert.sameValue(fromEval.length, 1);
	assert.sameValue(fromEval[0], undefined);
	assert.sameValue(Object.prototype.hasOwnProperty.call(fromEval, "0"), true);

	var fromOf = Array.from({ length: 1 }, Array.of);
	assert.sameValue(fromOf.length, 1);
	assert.sameValue(fromOf[0].length, 2);
	assert.sameValue(fromOf[0][0], undefined);
	assert.sameValue(fromOf[0][1], 0);
	assert.sameValue(Object.prototype.hasOwnProperty.call(fromOf[0], "0"), true);

	assert(compareArray(Array.from([,], x => typeof x), ["undefined"]));
	assert(compareArray(Array.from([,], Boolean), [false]));

	Object.prototype[0] = "proto";
	try {
		assert(compareArray(Array.from({ length: 1 }, String), ["proto"]));
		assert(compareArray(Array.from([,], String), ["proto"]));
	} finally {
		delete Object.prototype[0];
	}
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)

	vm := New()
	vm.Set("nilReturner", func(call FunctionCall) Value {
		return nil
	})
	for _, script := range []string{
		`var a = Array.from({ length: 1 }, nilReturner); a.length === 1 && Object.prototype.hasOwnProperty.call(a, "0") && a[0] === undefined`,
		`var b = Array.from([1], nilReturner); b.length === 1 && Object.prototype.hasOwnProperty.call(b, "0") && b[0] === undefined`,
	} {
		v, err := vm.RunString(script)
		if err != nil {
			t.Fatalf("%s failed: %v", script, err)
		}
		if !v.SameAs(valueTrue) {
			t.Fatalf("%s = %v, want true", script, v)
		}
	}
}

func TestArrayNilArgumentsPreserveDenseInvariant(t *testing.T) {
	vm := New()

	verifyDenseArray := func(t *testing.T, name string, arrVal Value, wantLen int) {
		t.Helper()
		vm.Set("arr", arrVal)
		vm.Set("wantLen", wantLen)
		v, err := vm.RunString(`
			arr.length === wantLen &&
			Object.prototype.hasOwnProperty.call(arr, "0") &&
			arr[0] === undefined &&
			arr.slice().length === wantLen &&
			arr.toSorted().length === wantLen
		`)
		if err != nil {
			t.Fatalf("%s verification failed: %v", name, err)
		}
		if !v.SameAs(valueTrue) {
			t.Fatalf("%s failed dense/undefined check", name)
		}
	}

	t.Run("Array constructor", func(t *testing.T) {
		ctor, ok := AssertConstructor(vm.Get("Array"))
		if !ok {
			t.Fatal("Array is not a constructor")
		}
		a1, err := ctor(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "new Array(nil)", a1, 1)

		a2, err := ctor(nil, nil, intToValue(1))
		if err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "new Array(nil, 1)", a2, 2)
	})

	t.Run("Array.of", func(t *testing.T) {
		ofVal, err := vm.RunString(`Array.of`)
		if err != nil {
			t.Fatal(err)
		}
		ofFn, ok := AssertFunction(ofVal)
		if !ok {
			t.Fatal("Array.of is not callable")
		}
		res, err := ofFn(vm.Get("Array"), nil, intToValue(1))
		if err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "Array.of(nil, 1)", res, 2)
	})

	t.Run("Array.prototype.push", func(t *testing.T) {
		pushVal, err := vm.RunString(`Array.prototype.push`)
		if err != nil {
			t.Fatal(err)
		}
		pushFn, _ := AssertFunction(pushVal)
		arr, _ := vm.RunString(`[]`)
		if _, err := pushFn(arr, nil, intToValue(1)); err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "push(nil, 1)", arr, 2)
	})

	t.Run("Array.prototype.unshift", func(t *testing.T) {
		unshiftVal, err := vm.RunString(`Array.prototype.unshift`)
		if err != nil {
			t.Fatal(err)
		}
		unshiftFn, _ := AssertFunction(unshiftVal)

		dense, _ := vm.RunString(`[1]`)
		if _, err := unshiftFn(dense, nil); err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "unshift dense", dense, 2)

		sparse, _ := vm.RunString(`[, 1]`)
		if _, err := unshiftFn(sparse, nil); err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "unshift sparse", sparse, 3)
	})

	t.Run("Array.prototype.splice", func(t *testing.T) {
		spliceVal, err := vm.RunString(`Array.prototype.splice`)
		if err != nil {
			t.Fatal(err)
		}
		spliceFn, _ := AssertFunction(spliceVal)

		dense, _ := vm.RunString(`[1]`)
		if _, err := spliceFn(dense, intToValue(0), intToValue(0), nil); err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "splice dense", dense, 2)

		sparse, _ := vm.RunString(`[, 1]`)
		if _, err := spliceFn(sparse, intToValue(0), intToValue(0), nil); err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "splice sparse", sparse, 3)
	})

	t.Run("Array.prototype.toSpliced", func(t *testing.T) {
		toSplicedVal, err := vm.RunString(`Array.prototype.toSpliced`)
		if err != nil {
			t.Fatal(err)
		}
		toSplicedFn, _ := AssertFunction(toSplicedVal)

		dense, _ := vm.RunString(`[1]`)
		resDense, err := toSplicedFn(dense, intToValue(0), intToValue(0), nil)
		if err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "toSpliced dense", resDense, 2)

		sparse, _ := vm.RunString(`[, 1]`)
		resSparse, err := toSplicedFn(sparse, intToValue(0), intToValue(0), nil)
		if err != nil {
			t.Fatal(err)
		}
		verifyDenseArray(t, "toSpliced sparse", resSparse, 3)
	})
}

func TestArrayCircularReferenceToString(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	var str = String(T);
	// Circular reference should be replaced with empty string
	str === "1,2,3,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceNumericOperation(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	try {
		var x = T % 2;  // This should not crash
		true;
	} catch (e) {
		false;
	}
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceJoin(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	var str = T.join(',');
	// Circular reference should be replaced with empty string
	str === "1,2,3,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceConcat(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	var str = '' + T;  // String concatenation
	// Circular reference should be replaced with empty string
	str === "1,2,3,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceToLocaleString(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	var str = T.toLocaleString();
	// Circular reference should be replaced with empty string
	str === "1,2,3,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,,";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayMultipleCircularReferences(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;
	T[76] = T;
	T[80] = T;
	var str = String(T);
	// Should handle multiple circular references - all should be empty strings
	str.split(',').length === 81;
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayNestedCircularReference(t *testing.T) {
	const SCRIPT = `
	var A = [1, 2];
	var B = [3, 4];
	A[2] = B;
	B[2] = A;  // Mutual circular reference
	var str = String(A);
	// A contains B which contains A - circular refs should be empty
	str === "1,2,3,4,";
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceAccessOK(t *testing.T) {
	const SCRIPT = `
	// These operations should still work fine
	var T = [1, 2, 3];
	T[42] = T;
	
	// Accessing circular reference is OK
	var same = T[42] === T;
	
	// Accessing elements through circular reference is OK
	var first = T[42][0];
	
	// Deep nesting is OK
	var deep = T[42][42][42][42][42][0];
	
	same && first === 1 && deep === 1;
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayCircularReferenceComparison(t *testing.T) {
	const SCRIPT = `
	var T = [1, 2, 3];
	T[42] = T;  // Create circular reference
	try {
		var result = T == 5;  // Comparison should not crash
		true;
	} catch (e) {
		false;
	}
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestArrayMethodsSkipHolesOfProxy(t *testing.T) {
	const SCRIPT = `
	var log = [];
	var p = new Proxy([1, , 3], {
		has: function(t, k) { log.push("has " + String(k)); return k in t; },
		get: function(t, k) { if (typeof k === "string") log.push("get " + k); return t[k]; }
	});
	var res = [
		Array.prototype.every.call(p, function(x) { return x; }),
		Array.prototype.some.call(p, function(x) { return x === undefined; }),
		Array.prototype.filter.call(p, function() { return true; }).length,
		1 in Array.prototype.map.call(p, function(x) { return x; }),
		Array.prototype.reduce.call(p, function(a, x) { return a + x; }),
		Array.prototype.reduceRight.call(p, function(a, x) { return a + x; }),
		1 in Array.prototype.slice.call(p),
	];
	var c = [].concat(p);
	res.push(c.length, 1 in c);
	var n = 0;
	Array.prototype.forEach.call(p, function() { n++; });
	res.push(n);
	// Without an initial value, reduce and reduceRight throw if there are only holes.
	var holes = new Proxy([, , ,], {});
	["reduce", "reduceRight"].forEach(function(name) {
		try {
			res.push(Array.prototype[name].call(holes, function() { return "called"; }));
		} catch (e) {
			res.push(e.name);
		}
	});
	// The proxy is only on the prototype chain.
	var a = [1, , 3];
	Object.setPrototypeOf(a, new Proxy([], { get: function(t, k, r) { return Reflect.get(t, k, r); } }));
	res.push(a.every(function(x) { return x; }));
	// HasProperty comes first, Get only follows if the property exists.
	log.length = 0;
	Array.prototype.forEach.call(p, function() {});
	res.push(log.join());
	log.length = 0;
	[].concat(p);
	res.push(log.join());
	// at() only does Get.
	log.length = 0;
	Array.prototype.at.call(p, 1);
	res.push(log.join());
	res.join("|");
	`
	testScript(SCRIPT, asciiString("true|false|2|false|4|4|false|3|false|2|TypeError|TypeError|true|get length,has 0,get 0,has 1,has 2,get 2|get length,has 0,get 0,has 1,has 2,get 2|get length,get 1"), t)
}

func TestArrayIndexOfNilValue(t *testing.T) {
	vm := New()
	// An existing inherited property whose Go accessor returns nil has the value undefined.
	proto := vm.NewObject()
	if err := proto.DefineAccessorProperty("0", vm.ToValue(func(FunctionCall) Value { return nil }), nil, FLAG_TRUE, FLAG_TRUE); err != nil {
		t.Fatal(err)
	}
	obj := vm.NewObject()
	if err := obj.Set("length", 1); err != nil {
		t.Fatal(err)
	}
	if err := obj.SetPrototype(proto); err != nil {
		t.Fatal(err)
	}
	vm.Set("obj", obj)
	vm.Set("dyn", vm.NewDynamicArray(&testDynArray{r: vm, a: []Value{nil}}))
	const SCRIPT = `
	[
		Array.prototype.indexOf.call(obj, undefined),
		Array.prototype.lastIndexOf.call(obj, undefined),
		Array.prototype.indexOf.call(obj, null),
		Array.prototype.lastIndexOf.call(obj, null),
		Array.prototype.indexOf.call(dyn, undefined),
		Array.prototype.lastIndexOf.call(dyn, undefined),
	].join();
	`
	vm.testScript(SCRIPT, asciiString("0,0,-1,-1,0,0"), t)
}

func TestArrayWithReadsLengthBeforeIndex(t *testing.T) {
	const SCRIPT = `
	var log = [];
	var p = new Proxy([1, 2, 3], {
		get: function(t, k, r) { if (typeof k === "string") log.push("get " + k); return Reflect.get(t, k, r); }
	});
	var index = {
		valueOf: function() { log.push("valueOf"); return this.v; },
		toString: function() { log.push("toString"); return String(this.v); }
	};
	index.v = 1;
	var res = [Array.prototype.with.call(p, index, 9).join(), log.join()];
	log.length = 0;
	index.v = 5;
	try {
		Array.prototype.with.call(p, index, 9);
	} catch (e) {
		res.push(e.name, log.join());
	}
	res.join(";");
	`
	testScript(SCRIPT, asciiString("1,9,3;get length,valueOf,get 0,get 2;RangeError;get length,valueOf"), t)
}

func TestArrayChangedWhileConvertingArguments(t *testing.T) {
	const SCRIPT = `
	let a;
	function shrink(n) {
		a = [1, 2, 3, 4, 5];
		return {valueOf() { a.splice(0, 3); return n; }};
	}
	function grow(n) {
		a = [1, 2, 3, 4, 5];
		return {valueOf() { a.unshift(7, 8, 9); return n; }};
	}

	let i = shrink(4);
	assert.sameValue(a.indexOf(5, i), -1);
	i = grow(0);
	assert.sameValue(a.indexOf(5, i), -1);
	i = shrink(4);
	assert.sameValue(a.lastIndexOf(4, i), 0);
	i = shrink(3);
	assert.sameValue(a.includes(undefined, i), true);
	i = grow(0);
	assert.sameValue(a.includes(5, i), false);

	i = shrink(3);
	assert.sameValue(a.fill("x", i), a);
	assert.sameValue(JSON.stringify(a), '[4,5,null,"x","x"]');
	assert.sameValue(2 in a, false);

	i = shrink(3);
	assert.sameValue(a.copyWithin(i, 0), a);
	assert.sameValue(JSON.stringify(a), '[4,5,null,4,5]');

	i = shrink(1);
	assert(compareArray(a.with(i, "x"), [4, "x", undefined, undefined, undefined]));
	i = shrink(1);
	assert(compareArray(a.toSpliced(i, 1), [4, undefined, undefined, undefined]));
	i = grow(1);
	assert(compareArray(a.toSpliced(i, 1, "x"), [7, "x", 9, 1, 2]));

	i = shrink(1);
	const deleted = a.splice(i, 2, "x");
	assert.sameValue(JSON.stringify(deleted), '[5,null]');
	assert.sameValue(1 in deleted, false);
	assert.sameValue(JSON.stringify(a), '[4,"x",null,null]');
	assert.sameValue(2 in a, false);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySpliceChangedBySpecies(t *testing.T) {
	const SCRIPT = `
	let a = [1, 2, 3, 4, 5];
	const res = new Proxy([], {
		defineProperty(target, key, desc) {
			a.length = 1;
			return Reflect.defineProperty(target, key, desc);
		}
	});
	a.constructor = {[Symbol.species]: function() { return res; }};
	assert.sameValue(a.splice(0, 3), res);
	assert.sameValue(JSON.stringify(res), "[1,null,null]");
	assert.sameValue(a.length, 2);
	assert.sameValue(0 in a, false);

	a = [1, 2, 3, 4, 5];
	a.constructor = {[Symbol.species]: function() { return a; }};
	assert.sameValue(a.splice(0, 3), a);
	assert.sameValue(a.length, 2);
	assert.sameValue(0 in a, false);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySliceChangedBySpecies(t *testing.T) {
	const SCRIPT = `
	const a = [1, 2, 3, 4];
	a.constructor = {[Symbol.species]: function() {
		a.constructor = undefined;
		a.splice(1);
		return Object.setPrototypeOf([], null);
	}};
	const res = a.slice(2);
	assert.sameValue(res.length, 2);
	assert.sameValue(0 in res, false);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayChangedWhileSorting(t *testing.T) {
	const SCRIPT = `
	let a = [3, 1, 2];
	a.sort((x, y) => { a.length = 1; return x - y; });
	assert(compareArray(a, [1, 2, 3]));

	a = [3, 1, 2];
	a.sort((x, y) => { a[3] = "x"; return x - y; });
	assert(compareArray(a, [1, 2, 3, "x"]));

	const b = {toString() { a.length = 0; return "b"; }};
	a = [b, "a"];
	a.sort();
	assert(compareArray(a, ["a", b]));

	a = [3, 1, 2];
	a.sort((x, y) => { a[0] = 99; return x - y; });
	assert(compareArray(a, [1, 2, 3]));

	a = [3, 1, 2];
	assert.throws(Test262Error, () => a.sort((x, y) => {
		if (x + y === 3) {
			throw new Test262Error();
		}
		return x - y;
	}));
	assert(compareArray(a, [3, 1, 2]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySpeciesResultObservedByCallbacks(t *testing.T) {
	const SCRIPT = `
	let a = [1, 2];
	let seen;
	a.constructor = {[Symbol.species]: function() { return a; }};
	let r = a.map(function(v, i, arr) {
		if (i === 1) {
			seen = arr[0];
		}
		return v * 2;
	});
	assert.sameValue(r, a);
	assert.sameValue(seen, 2);
	assert(compareArray(a, [2, 4]));

	a = [1, 2];
	a.constructor = {[Symbol.species]: function() { return a; }};
	a.map(function(v, i, arr) {
		if (i === 1) {
			arr[0] = 99;
		}
		return v * 2;
	});
	assert(compareArray(a, [99, 4]));

	a = [1, 2];
	let res = [];
	a.constructor = {[Symbol.species]: function() { return res; }};
	a.map(function(v, i) {
		if (i === 1) {
			seen = res[0];
		}
		return v * 2;
	});
	assert.sameValue(seen, 2);
	assert(compareArray(res, [2, 4]));

	a = [1, 2];
	res = [];
	a.constructor = {[Symbol.species]: function() { return res; }};
	a.filter(function(v, i) {
		if (i === 1) {
			seen = res[0];
		}
		return true;
	});
	assert.sameValue(seen, 1);
	assert(compareArray(res, [1, 2]));

	a = [1, 2];
	a.constructor = {[Symbol.species]: function() { return a; }};
	a.filter(function(v, i, arr) {
		if (i === 1) {
			arr[0] = 99;
		}
		return true;
	});
	assert(compareArray(a, [99, 2]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayConcatChangedBySpecies(t *testing.T) {
	const SCRIPT = `
	let a = [1, 2];
	a.constructor = {[Symbol.species]: function() { return a; }};
	const r = a.concat([3]);
	assert.sameValue(r, a);
	assert(compareArray(a, [1, 2, 3]));

	a = [1, 2];
	const res = [9, 9, 9];
	a.constructor = {[Symbol.species]: function() { return res; }};
	const r2 = a.concat([3]);
	assert.sameValue(r2, res);
	assert(compareArray(res, [1, 2, 3]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayToLocaleStringChangedDuringCallbacks(t *testing.T) {
	const SCRIPT = `
	const a = [{toLocaleString() { a.splice(0, 1, "x", "y", "z"); return "o"; }}, 2, 3];
	assert.sameValue(a.toLocaleString(), "o,y,z");

	const b = [{toLocaleString() {
		Object.defineProperty(b, 1, {get() { return "getter"; }});
		return "first";
	}}, "second"];
	assert.sameValue(b.toLocaleString(), "first,getter");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayFromResultObservedByGetters(t *testing.T) {
	const SCRIPT = `
	let result;
	const source = {
		get length() { return 2; },
		get 0() { return 1; },
		get 1() { return result[0]; }
	};
	function C() {
		result = Object.setPrototypeOf([], null);
		return result;
	}
	const r = Array.from.call(C, source);
	assert.sameValue(r, result);
	assert.sameValue(r[0], 1);
	assert.sameValue(r[1], 1);

	let i = 0;
	const iterable = {
		[Symbol.iterator]() {
			return {
				next() {
					let v;
					if (i === 0) {
						v = 1;
					} else if (i === 1) {
						v = result[0];
					} else {
						return {done: true};
					}
					i++;
					return {value: v, done: false};
				}
			};
		}
	};
	const r2 = Array.from.call(C, iterable);
	assert.sameValue(r2, result);
	assert.sameValue(r2[0], 1);
	assert.sameValue(r2[1], 1);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayFromCustomIterator(t *testing.T) {
	const SCRIPT = `
	const a = [1, 2];
	a[Symbol.iterator] = () => [7, 8].values();
	assert(compareArray(Array.from(a), [7, 8]));

	function C() {
		return Object.setPrototypeOf([], null);
	}
	const r = Array.from.call(C, a);
	assert.sameValue(r.length, 2);
	assert.sameValue(r[0], 7);
	assert.sameValue(r[1], 8);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayFastPathWithProto(t *testing.T) {
	r := New()
	check := func(script string, expected bool) {
		t.Helper()
		v, err := r.RunString(script)
		if err != nil {
			t.Fatal(err)
		}
		if res := r.checkStdArrayObjWithProto(v.(*Object)) != nil; res != expected {
			t.Fatalf("%s: %v", script, res)
		}
	}
	check(`[1, 2, 3]`, true)
	check(`class A extends Array {}; A.of(1, 2, 3)`, true)
	check(`class B extends A {}; B.of(1, 2, 3)`, true)
	check(`class C extends B {}; C.of(1, 2, 3)`, false)
	check(`Array.prototype.custom = 1; [1, 2, 3]`, true)
	check(`Object.setPrototypeOf([1, 2, 3], new Proxy([], {}))`, false)
	check(`Object.setPrototypeOf([1, 2, 3], Object.freeze([1]))`, false)
	check(`Object.defineProperty(Object.prototype, "5", {value: 1, configurable: true}); [1, 2, 3]`, false)
	check(`delete Object.prototype[5]; [1, 2, 3]`, true)
	check(`Object.defineProperty(Array.prototype, "5", {set() {}, configurable: true}); [1, 2, 3]`, false)
	check(`delete Array.prototype[5]; [1, 2, 3]`, true)
}

func TestArrayInsertNonExtensible(t *testing.T) {
	const SCRIPT = `
	const a = Object.preventExtensions([1, 2]);
	assert.throws(TypeError, () => a.unshift(0));
	assert.throws(TypeError, () => a.splice(0, 0, 0));
	assert.sameValue(a.length, 2);
	assert.sameValue(a.shift(), 1);
	assert(compareArray(a, [2]));

	class A extends Array {
		static get [Symbol.species]() {
			return function() { return Object.preventExtensions([]); };
		}
	}
	assert.throws(TypeError, () => A.of(1, 2).slice());
	assert.throws(TypeError, () => A.of(1, 2).splice(0, 1));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySpliceInheritedSetter(t *testing.T) {
	const SCRIPT = `
	const values = [];
	Object.defineProperty(Array.prototype, "2", {set(v) { values.push(v); }, configurable: true});
	try {
		[1, 2].splice(0, 0, 0);
	} finally {
		delete Array.prototype[2];
	}
	assert.sameValue(values.join(), "2");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayShiftQueue(t *testing.T) {
	const SCRIPT = `
	const queue = [];
	let next = 0, expected = 0;
	for (let i = 0; i < 2000; i++) {
		for (let j = 0; j < i % 4; j++) {
			queue.push(next++);
		}
		if (i % 7 === 0) {
			queue.unshift(--expected);
		}
		if (queue.length > 0) {
			assert.sameValue(queue.shift(), expected++);
		}
		assert.sameValue(queue.length, next - expected);
	}
	while (queue.length > 0) {
		assert.sameValue(queue.shift(), expected++);
	}
	assert.sameValue(expected, next);
	assert.sameValue(queue.shift(), undefined);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func benchmarkArrayScript(b *testing.B, setup, script string) {
	r := New()
	if _, err := r.RunString(setup); err != nil {
		b.Fatal(err)
	}
	prg := MustCompile("test.js", script, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := r.RunProgram(prg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkArrayShiftPush(b *testing.B) {
	benchmarkArrayScript(b, `var a = Array.from({length: 10000}, (_, i) => i);`, `a.push(a.shift());`)
}

func BenchmarkArrayUnshiftPop(b *testing.B) {
	benchmarkArrayScript(b, `var a = Array.from({length: 10000}, (_, i) => i);`, `a.unshift(a.pop());`)
}

func BenchmarkArraySlice(b *testing.B) {
	benchmarkArrayScript(b, `var a = Array.from({length: 10000}, (_, i) => i);`, `a.slice();`)
}
