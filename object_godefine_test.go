package goja

import (
	"testing"
)

func TestHostObjectDefinePropertyWithoutValue(t *testing.T) {
	type testStruct struct {
		A int
		B string
	}

	for _, tc := range []struct {
		name string
		mk   func(vm *Runtime) interface{}
	}{
		{"map[string]interface{}", func(*Runtime) interface{} { return map[string]interface{}{"1": 42} }},
		{"map[string]int", func(*Runtime) interface{} { return map[string]int{"1": 42} }},
		{"map[int]int", func(*Runtime) interface{} { return map[int]int{1: 42} }},
		{"[]interface{}", func(*Runtime) interface{} { return []interface{}{0, 42} }},
		{"*[]interface{}", func(*Runtime) interface{} { return &[]interface{}{0, 42} }},
		{"[]int", func(*Runtime) interface{} { return []int{0, 42} }},
		{"*[2]int", func(*Runtime) interface{} { return &[2]int{0, 42} }},
		{"DynamicObject", func(vm *Runtime) interface{} {
			return vm.NewDynamicObject(&testDynObject{r: vm, m: map[string]Value{"1": intToValue(42)}})
		}},
		{"DynamicArray", func(vm *Runtime) interface{} {
			return vm.NewDynamicArray(&testDynArray{r: vm, a: []Value{intToValue(0), intToValue(42)}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm := New()
			vm.Set("o", tc.mk(vm))
			vm.testScriptWithTestLib(`
			Object.defineProperty(o, "1", {enumerable: true});
			assert.sameValue(o[1], 42, "string key");
			Object.defineProperty(o, 1, {writable: true});
			assert.sameValue(o[1], 42, "integer key");
			assert(Reflect.defineProperty(o, 1, {}));
			assert.sameValue(o[1], 42, "empty descriptor");
			`, _undefined, t)
		})
	}

	t.Run("seal", func(t *testing.T) {
		vm := New()
		vm.Set("m", map[string]interface{}{"a": 1})
		vm.Set("mr", map[string]int{"a": 1})
		vm.Set("s", []interface{}{1, 2})
		vm.Set("sr", []int{1, 2})
		vm.Set("st", &testStruct{A: 1, B: "b"})
		vm.testScriptWithTestLib(`
		assert.sameValue(JSON.stringify([m, mr, s, sr, st].map(Object.seal)),
			'[{"a":1},{"a":1},[1,2],[1,2],{"A":1,"B":"b"}]');
		assert.throws(TypeError, () => {"use strict"; m.b = 1});
		`, _undefined, t)
	})

	t.Run("new property", func(t *testing.T) {
		vm := New()
		vm.Set("m", map[string]interface{}{})
		vm.Set("s", []interface{}{1})
		vm.Set("st", &testStruct{})
		vm.testScriptWithTestLib(`
		Object.defineProperty(m, "a", {writable: true});
		assert("a" in m);
		assert.sameValue(m.a, null);
		Object.defineProperty(s, 1, {writable: true});
		assert.sameValue(s.length, 2);
		assert.throws(TypeError, () => Object.defineProperty(st, "C", {writable: true}));
		`, _undefined, t)
	})
}
