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
