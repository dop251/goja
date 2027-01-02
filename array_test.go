package goja

import (
	"reflect"
	"testing"
)

func TestArray1(t *testing.T) {
	r := &Runtime{}
	a := r.newArray(nil)
	a.setOwnIdx(valueInt(0), asciiString("test"), true)
	if l := a.getStr("length", nil).ToInteger(); l != 1 {
		t.Fatalf("Unexpected length: %d", l)
	}
}

func TestArrayExportProps(t *testing.T) {
	vm := New()
	arr := vm.NewArray()
	err := arr.DefineDataProperty("0", vm.ToValue(true), FLAG_TRUE, FLAG_FALSE, FLAG_TRUE)
	if err != nil {
		t.Fatal(err)
	}
	actual := arr.Export()
	expected := []interface{}{true}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("Expected: %#v, actual: %#v", expected, actual)
	}
}

func TestArrayCanonicalIndex(t *testing.T) {
	const SCRIPT = `
	var a = [];
	a["00"] = 1;
	a["01"] = 2;
	if (a[0] !== undefined) {
		throw new Error("a[0]");
	}
	`

	testScript(SCRIPT, _undefined, t)
}

func TestArrayDeleteLengthStrict(t *testing.T) {
	const SCRIPT = `
	function check(label, a) {
		var len = a.length;
		if (delete a.length !== false) {
			throw new Error(label + ": sloppy delete");
		}
		if (Reflect.deleteProperty(a, "length") !== false) {
			throw new Error(label + ": Reflect.deleteProperty");
		}
		var thrown = false;
		try {
			(function() {
				"use strict";
				delete a.length;
			})();
		} catch (e) {
			thrown = e instanceof TypeError;
		}
		if (!thrown) {
			throw new Error(label + ": no TypeError");
		}
		if (a.length !== len) {
			throw new Error(label + ": length changed");
		}
	}

	check("dense", [1, 2, 3]);
	var sparse = [];
	sparse[100000] = 1;
	check("sparse", sparse);
	`

	testScript(SCRIPT, _undefined, t)
}

func BenchmarkArrayGetStr(b *testing.B) {
	b.StopTimer()
	r := New()
	v := &Object{runtime: r}

	a := &arrayObject{
		baseObject: baseObject{
			val:        v,
			extensible: true,
		},
	}
	v.self = a

	a.init()

	v.setOwn(valueInt(0), asciiString("test"), false)
	b.StartTimer()

	for i := 0; i < b.N; i++ {
		a.getStr("0", nil)
	}

}

func BenchmarkArrayGet(b *testing.B) {
	b.StopTimer()
	r := New()
	v := &Object{runtime: r}

	a := &arrayObject{
		baseObject: baseObject{
			val:        v,
			extensible: true,
		},
	}
	v.self = a

	a.init()

	var idx Value = valueInt(0)

	v.setOwn(idx, asciiString("test"), false)

	b.StartTimer()

	for i := 0; i < b.N; i++ {
		v.get(idx, nil)
	}

}

func BenchmarkArrayPut(b *testing.B) {
	b.StopTimer()
	r := New()

	v := &Object{runtime: r}

	a := &arrayObject{
		baseObject: baseObject{
			val:        v,
			extensible: true,
		},
	}

	v.self = a

	a.init()

	var idx Value = valueInt(0)
	var val Value = asciiString("test")

	b.StartTimer()

	for i := 0; i < b.N; i++ {
		v.setOwn(idx, val, false)
	}

}

func BenchmarkArraySetEmpty(b *testing.B) {
	r := New()
	_ = r.Get("Array").(*Object).Get("prototype").String() // materialise Array.prototype
	a := r.NewArray(0, 0)
	values := a.self.(*arrayObject).values
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		values[0] = nil
		a.self.setOwnIdx(0, valueTrue, true)
	}
}

func TestArrayProtoUnscopables(t *testing.T) {
	const SCRIPT = `
	var u = Array.prototype[Symbol.unscopables];
	assert.sameValue(Object.getPrototypeOf(u), null, "prototype");
	assert(compareArray(Object.getOwnPropertyNames(u), [
		"at", "copyWithin", "entries", "fill", "find", "findIndex", "findLast", "findLastIndex",
		"flat", "flatMap", "includes", "keys", "toReversed", "toSorted", "toSpliced", "values"
	]), "own property names");

	var at = "outer";
	with ([]) {
		assert.sameValue(at, "outer", "at is unscopable");
	}
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoAtLengthBeforeIndex(t *testing.T) {
	const SCRIPT = `
	var order = [];
	var obj = {
		get length() {
			order.push("length");
			return 2;
		},
		0: "a",
		1: "b"
	};
	var index = {
		valueOf: function() {
			order.push("index");
			return -1;
		}
	};
	assert.sameValue(Array.prototype.at.call(obj, index), "b", "result");
	assert(compareArray(order, ["length", "index"]), "order: " + order);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayNonWritableLengthSetDoesNotConvert(t *testing.T) {
	const SCRIPT = `
	function check(a) {
		Object.freeze(a);
		var calls = 0;
		var v = { valueOf: function() { calls++; return 3; } };
		a.length = "s";
		assert.sameValue(a.length, 3, "sloppy invalid length");
		a.length = v;
		assert.sameValue(calls, 0, "valueOf calls");
		assert.throws(TypeError, function() {
			"use strict";
			a.length = "s";
		}, "strict invalid length");
		assert.throws(TypeError, function() {
			"use strict";
			a.length = v;
		}, "strict object");
		assert.sameValue(calls, 0, "valueOf calls (strict)");
		assert.throws(RangeError, function() {
			Object.defineProperty(a, "length", {value: "s"});
		}, "defineProperty still converts first");
	}
	check([1, 2, 3]);
	var s = [1, 2, 3];
	s[100000] = 1;
	s.length = 3;
	check(s);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTemplatedArrayFrozenPrototypeLengthSetDoesNotConvert(t *testing.T) {
	const SCRIPT = `
	var proto = Array.prototype;
	Object.freeze(proto);
	assert.sameValue(Object.isFrozen(proto), true, "frozen");

	var calls = 0;
	var v = { valueOf: function() { calls++; return 0; } };

	assert.throws(TypeError, function() {
		"use strict";
		proto.length = "s";
	}, "strict invalid length");
	assert.sameValue(calls, 0, "valueOf calls (strict invalid)");

	assert.throws(TypeError, function() {
		"use strict";
		proto.length = v;
	}, "strict object");
	assert.sameValue(calls, 0, "valueOf calls (strict object)");

	assert.sameValue(proto.length, 0, "length kept");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayMethodsLengthChangedByArguments(t *testing.T) {
	const SCRIPT = `
	function check(name, expected, call, length) {
		var a = [1, 2, 3, 4];
		var res = call(a, function(value) {
			return {
				valueOf: function() {
					while (a.length > length) {
						delete a[a.length - 1];
						a.length--;
					}
					return value;
				}
			};
		});
		assert(compareArray(res, expected), name + ": " + res);
	}
	check("fill", [9, 9, 9, 9], function(a, n) { return a.fill(9, n(0), 4); }, 0);
	check("copyWithin", [1, 1], function(a, n) { return a.copyWithin(1, 0, n(3)); }, 1);
	check("slice", [1, undefined, undefined], function(a, n) { return a.slice(0, n(3)); }, 1);
	check("splice", [undefined, undefined], function(a, n) { return a.splice(1, n(2), 7, 8, 9); }, 0);
	check("splice target", [1, 7, 8, 9, undefined], function(a, n) { a.splice(1, n(2), 7, 8, 9); return a; }, 1);
	check("toSpliced", [1, 7, 8, 9, undefined], function(a, n) { return a.toSpliced(1, n(2), 7, 8, 9); }, 1);
	check("with", [1, 7, undefined, undefined], function(a, n) { return a.with(n(1), 7); }, 1);
	check("indexOf", [-1], function(a, n) { return [a.indexOf(3, n(1))]; }, 0);
	check("lastIndexOf", [-1], function(a, n) { return [a.lastIndexOf(3, n(3))]; }, 0);
	check("includes", [true], function(a, n) { return [a.includes(undefined, n(1))]; }, 0);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySortChangedByCompareFunction(t *testing.T) {
	const SCRIPT = `
	var a = [4, 2, 3, 1];
	a.sort(function(x, y) {
		a.length = 0;
		return x - y;
	});
	assert(compareArray(a, [1, 2, 3, 4]), "shrunk: " + a);

	a = [4, , 2, , 1];
	a.sort(function(x, y) {
		a.length = 1;
		return x - y;
	});
	assert(compareArray(a, [1, 2, 4]), "shrunk with holes: " + a);

	a = [3, , 1];
	a.sort(function(x, y) {
		a[1] = 2;
		return x - y;
	});
	assert(compareArray(a, [1, 3, undefined]), "filled hole: " + a);
	assert.sameValue(a.hasOwnProperty(2), false);
	assert.sameValue(a.includes(undefined), true);

	a = [4, 2, 3, 1];
	assert.throws(Test262Error, function() {
		a.sort(function(x, y) {
			throw new Test262Error();
		});
	});
	assert(compareArray(a, [4, 2, 3, 1]), "exception: " + a);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArraySpliceIntoItself(t *testing.T) {
	const SCRIPT = `
	var a = [1, 2, 3, 4], C = function() {};
	C[Symbol.species] = function() {
		return a;
	};
	a.constructor = C;
	assert.sameValue(a.splice(1, 2, 5), a);
	assert(compareArray(a, [2, 5, undefined]), "" + a);
	assert.sameValue(a.hasOwnProperty(2), false);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayProtoStaleLength(t *testing.T) {
	t.Run("slice", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3, 4];
		a.constructor = {};
		a.constructor[Symbol.species] = function() {
			delete a.constructor;
			a.splice(0);
			return Object.setPrototypeOf([], null);
		};
		var res = a.slice(2, 4);
		assert.sameValue(res.length, 2, "length");
		assert.sameValue(0 in res, false, "res[0] is hole");
		assert.sameValue(1 in res, false, "res[1] is hole");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("splice_species_proxy_shrink", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3, 4];
		a.constructor = {};
		a.constructor[Symbol.species] = function() {
			return new Proxy([], {
				defineProperty: function(target, key, desc) {
					a.length = 0;
					return Reflect.defineProperty(target, key, desc);
				}
			});
		};
		var res = a.splice(1, 2, 99);
		assert.sameValue(res.length, 2, "deleted length");
		assert.sameValue(res[0], 2, "res[0]");
		assert.sameValue(1 in res, false, "res[1] is hole");
		assert.sameValue(a.length, 3, "new length");
		assert.sameValue(0 in a, false, "a[0] is hole");
		assert.sameValue(a[1], 99, "a[1]");
		assert.sameValue(2 in a, false, "a[2] is hole");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("splice_species_returns_self", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3, 4];
		a.constructor = {};
		a.constructor[Symbol.species] = function() {
			return a;
		};
		var res = a.splice(1, 2, 99);
		assert.sameValue(res, a, "returns self");
		assert.sameValue(a.length, 3, "new length");
		assert.sameValue(a[0], 2, "a[0]");
		assert.sameValue(a[1], 99, "a[1]");
		assert.sameValue(2 in a, false, "a[2] is hole");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("splice", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3, 4];
		var res = a.splice({ valueOf: function() { a.splice(0); return 2; } }, 1, 99);
		assert.sameValue(res.length, 1, "deleted length");
		assert.sameValue(0 in res, false, "deleted[0] is hole");
		assert.sameValue(a.length, 4, "new length");
		assert.sameValue(a[2], 99, "inserted item");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("with", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3];
		var res = a.with({ valueOf: function() { a.splice(0); return 1; } }, 42);
		assert.sameValue(res.length, 3, "length");
		assert.sameValue(res[0], undefined, "res[0]");
		assert.sameValue(res[1], 42, "res[1]");
		assert.sameValue(res[2], undefined, "res[2]");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("toSpliced", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3, 4];
		var res = a.toSpliced({ valueOf: function() { a.splice(0); return 2; } }, 1, 99);
		assert.sameValue(res.length, 4, "length");
		assert.sameValue(res[0], undefined, "res[0]");
		assert.sameValue(res[1], undefined, "res[1]");
		assert.sameValue(res[2], 99, "res[2]");
		assert.sameValue(res[3], undefined, "res[3]");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})

	t.Run("toSpliced_equal_count_shrunk", func(t *testing.T) {
		const SCRIPT = `
		var a = [1, 2, 3];
		var res = a.toSpliced({ valueOf: function() { a.splice(1); return 1; } }, 1, 99);
		assert.sameValue(res.length, 3, "length");
		assert.sameValue(res[0], 1, "res[0]");
		assert.sameValue(res[1], 99, "res[1]");
		assert.sameValue(res[2], undefined, "res[2]");
		`
		testScriptWithTestLib(SCRIPT, _undefined, t)
	})
}

func TestArrayHolesAfterRemovingElements(t *testing.T) {
	const SCRIPT = `
	function check(remove) {
		var a = [1, 2, 3];
		remove(a);
		a[3] = 4;
		assert.sameValue(a.includes(undefined), true, remove + ": includes()");
		assert.sameValue(a.concat().hasOwnProperty(2), false, remove + ": concat()");
		assert.sameValue(a.slice().hasOwnProperty(2), false, remove + ": slice()");
	}
	check(function(a) { a.pop(); });
	check(function(a) { a.length = 1; });
	check(function(a) { a.length = 0; });

	var a = [1, , 3];
	Object.defineProperty(a, 0, {value: 5, writable: true, enumerable: true, configurable: true});
	assert.sameValue(a.includes(undefined), true, "redefined element");

	a = [1, 2];
	Object.defineProperty(a, 0, {get: function() { return 3; }, configurable: true});
	Object.defineProperty(a, 0, {get: function() { return 4; }, configurable: true});
	delete a[0];
	a[0] = 5;
	assert(compareArray(a.slice(), [5, 2]), "redefined accessor");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayShiftUnshiftCounters(t *testing.T) {
	const SCRIPT = `
	var a = [1, 2, 3];
	Object.setPrototypeOf(a, null);
	Array.prototype.shift.call(a);
	a[3] = 4;
	assert.sameValue(Array.prototype.includes.call(a, undefined), true, "shift");

	a = [1, 2];
	Object.setPrototypeOf(a, null);
	Array.prototype.unshift.call(a, 3);
	assert.sameValue(a[0], 3, "unshift a[0]");
	assert.sameValue(a[1], 1, "unshift a[1]");
	assert.sameValue(a[2], 2, "unshift a[2]");
	assert.sameValue(a.length, 3, "unshift length");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayForInHoleFilledDuringLoop(t *testing.T) {
	const SCRIPT = `
	const a = [1, 2, 3];
	delete a[1];
	const keys = [];
	for (const k in a) {
		if (k === "0") a[1] = "x";
		keys.push(k);
	}
	if (keys.join(",") !== "0,2") {
		throw new Error("dense: got " + keys.join(","));
	}

	// sparse array
	const b = [];
	b[0] = 1;
	b[10000] = 3;
	const keys2 = [];
	for (const k in b) {
		if (k === "0") b[5000] = "x";
		keys2.push(k);
	}
	if (keys2.join(",") !== "0,10000") {
		throw new Error("sparse: got " + keys2.join(","));
	}

	// a key removed during the loop must not be visited
	const c = [1, 2, 3];
	const keys3 = [];
	for (const k in c) {
		if (k === "0") delete c[2];
		keys3.push(k);
	}
	if (keys3.join(",") !== "0,1") {
		throw new Error("removed: got " + keys3.join(","));
	}

	// sparse keys removed during the loop must not be visited, and the
	// iterator must not skip keys after earlier items have been removed
	const d = [];
	d[0] = 0;
	d[5] = 5;
	d[7] = 7;
	d[10] = 10;
	const keys4 = [];
	for (const k in d) {
		if (k === "0") {
			delete d[0];
			delete d[5];
		}
		keys4.push(k);
	}
	if (keys4.join(",") !== "0,7,10") {
		throw new Error("sparse removed: got " + keys4.join(","));
	}
	`
	testScript(SCRIPT, _undefined, t)
}

func TestArrayLengthChangingOptimizationsWithNonWritableLength(t *testing.T) {
	const SCRIPT = `
	var a = [1, 2, 3];
	Object.defineProperty(a, "length", {writable: false});
	assert.throws(TypeError, function() { a.splice(3, 0, 4, 5); });
	assert.sameValue(a.length, 3, "splice length");
	assert.sameValue(a[0], 1, "splice a[0]");
	assert.sameValue(a[1], 2, "splice a[1]");
	assert.sameValue(a[2], 3, "splice a[2]");
	assert.sameValue(Object.prototype.hasOwnProperty.call(a, 3), false, "splice a[3]");

	a = [1, 2, 3];
	Object.setPrototypeOf(a, null);
	Object.defineProperty(a, "length", {writable: false});
	assert.throws(TypeError, function() { Array.prototype.unshift.call(a, 0); });
	assert.sameValue(a.length, 3, "unshift length");
	assert.sameValue(a[0], 1, "unshift a[0]");
	assert.sameValue(a[1], 2, "unshift a[1]");
	assert.sameValue(a[2], 3, "unshift a[2]");
	assert.sameValue(Object.prototype.hasOwnProperty.call(a, 3), false, "unshift a[3]");

	a = [1, 2, 3];
	Object.setPrototypeOf(a, null);
	Object.defineProperty(a, "length", {writable: false});
	assert.throws(TypeError, function() { Array.prototype.shift.call(a); });
	assert.sameValue(a.length, 3, "shift length");
	assert.sameValue(a[0], 2, "shift a[0]");
	assert.sameValue(a[1], 3, "shift a[1]");
	assert.sameValue(Object.prototype.hasOwnProperty.call(a, 2), false, "shift a[2]");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
