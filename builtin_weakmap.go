package goja

import (
	"runtime"
	"sync"
	"weak"
)

// weakMapRefs are the values that weakMaps hold for a key. They are only reachable through the key, so that they do not
// keep it alive.
type weakMapRefs struct {
	m map[weak.Pointer[weakMap]]Value

	// self is the weak pointer to this. It is kept because weak.Make() is slow for an object with many cleanups.
	self weak.Pointer[weakMapRefs]

	sync.Mutex
}

func newWeakMapRefs() *weakMapRefs {
	refs := &weakMapRefs{
		m: make(map[weak.Pointer[weakMap]]Value),
	}
	refs.self = weak.Make(refs)
	return refs
}

// weakMapKeys are the keys of a weakMap, so that their values can be removed when the weakMap becomes unreachable.
// Each key has a cleanup which removes it from here. The weakMap itself only has one, as the time that the runtime takes
// to add, find or remove one of an object is proportional to the number of those that it has.
type weakMapKeys struct {
	m map[weak.Pointer[weakMapRefs]]runtime.Cleanup
	sync.Mutex
}

type weakMap struct {
	// self is the weak pointer to this, set with keys when the first value is.
	self weak.Pointer[weakMap]
	keys *weakMapKeys
}

func (wm *weakMap) init() {
	keys := &weakMapKeys{
		m: make(map[weak.Pointer[weakMapRefs]]runtime.Cleanup),
	}
	wm.self = weak.Make(wm)
	wm.keys = keys

	// This is to ensure keys do not keep values alive after weakMap becomes unreachable
	runtime.AddCleanup(wm, func(p weak.Pointer[weakMap]) {
		keys.Lock()
		m := keys.m
		keys.m = nil
		keys.Unlock()
		for refPtr, cleanup := range m {
			cleanup.Stop()
			if refs := refPtr.Value(); refs != nil {
				refs.Lock()
				delete(refs.m, p)
				refs.Unlock()
			}
		}
	}, wm.self)
}

func (wm *weakMap) set(refs *weakMapRefs, value Value) {
	if wm.keys == nil {
		wm.init()
	}
	refs.Lock()
	_, exists := refs.m[wm.self]
	refs.m[wm.self] = value
	refs.Unlock()
	if exists {
		return
	}
	keys := wm.keys

	// This is to prevent the key from taking memory in the weakMap after it becomes unreachable
	cleanup := runtime.AddCleanup(refs, func(p weak.Pointer[weakMapRefs]) {
		keys.Lock()
		delete(keys.m, p)
		keys.Unlock()
	}, refs.self)
	keys.Lock()
	keys.m[refs.self] = cleanup
	keys.Unlock()
	runtime.KeepAlive(wm)
	runtime.KeepAlive(refs)
}

func (wm *weakMap) get(refs *weakMapRefs) (res Value) {
	if refs != nil && wm.keys != nil {
		refs.Lock()
		res = refs.m[wm.self]
		refs.Unlock()
	}
	return
}

func (wm *weakMap) remove(refs *weakMapRefs) (removed bool) {
	if refs != nil && wm.keys != nil {
		refs.Lock()
		if _, removed = refs.m[wm.self]; removed {
			delete(refs.m, wm.self)
		}
		refs.Unlock()
		if removed {
			wm.keys.Lock()
			cleanup := wm.keys.m[refs.self]
			delete(wm.keys.m, refs.self)
			wm.keys.Unlock()
			cleanup.Stop()
		}
	}
	return
}

func (wm *weakMap) has(refs *weakMapRefs) (exists bool) {
	if refs != nil && wm.keys != nil {
		refs.Lock()
		_, exists = refs.m[wm.self]
		refs.Unlock()
	}
	return
}

type weakMapObject struct {
	baseObject
	m weakMap
}

func (wmo *weakMapObject) init() {
	wmo.baseObject.init()
}

func (r *Runtime) weakMapProto_delete(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.delete called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	if wmo.m.remove(r.getWeakMapRefs(call.Argument(0), false)) {
		return valueTrue
	}
	return valueFalse
}

func (r *Runtime) weakMapProto_get(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.get called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	res := wmo.m.get(r.getWeakMapRefs(call.Argument(0), false))
	if res == nil {
		return _undefined
	}
	return res
}

func (r *Runtime) weakMapProto_getOrInsert(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.getOrInsert called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	refs := r.weakMapKeyRefs(call.Argument(0))
	if v := wmo.m.get(refs); v != nil {
		return v
	}
	value := call.Argument(1)
	wmo.m.set(refs, value)
	return value
}

func (r *Runtime) weakMapProto_getOrInsertComputed(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.getOrInsertComputed called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	key := call.Argument(0)
	refs := r.weakMapKeyRefs(key)
	callbackFn := r.toCallable(call.Argument(1))
	if v := wmo.m.get(refs); v != nil {
		return v
	}
	value := callbackFn(FunctionCall{This: _undefined, Arguments: []Value{key}})
	wmo.m.set(refs, value)
	return value
}

func (r *Runtime) weakMapProto_has(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.has called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	if wmo.m.has(r.getWeakMapRefs(call.Argument(0), false)) {
		return valueTrue
	}
	return valueFalse
}

func (r *Runtime) weakMapProto_set(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.set called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	wmo.m.set(r.weakMapKeyRefs(call.Argument(0)), call.Argument(1))
	return call.This
}

// getWeakMapRefs returns the weakMapRefs of v, or nil if v cannot be held weakly
// (https://tc39.es/ecma262/#sec-canbeheldweakly) or, unless create is true, if v has never been used as a weak key.
func (r *Runtime) getWeakMapRefs(v Value, create bool) *weakMapRefs {
	switch v := v.(type) {
	case *Object:
		return v.getWeakMapRefs(create)
	case *Symbol:
		if !r.isRegisteredSymbol(v) {
			return v.getWeakMapRefs(create)
		}
	}
	return nil
}

func (r *Runtime) weakMapKeyRefs(key Value) *weakMapRefs {
	if refs := r.getWeakMapRefs(key, true); refs != nil {
		return refs
	}
	panic(r.NewTypeError("Invalid value used as weak map key: %s", key.String()))
}

func (r *Runtime) needNew(name string) *Object {
	return r.NewTypeError("Constructor %s requires 'new'", name)
}

func (r *Runtime) builtin_newWeakMap(args []Value, newTarget *Object) *Object {
	if newTarget == nil {
		panic(r.needNew("WeakMap"))
	}
	proto := r.getPrototypeFromCtor(newTarget, r.global.WeakMap, r.global.WeakMapPrototype)
	o := &Object{runtime: r}

	wmo := &weakMapObject{}
	wmo.class = classObject
	wmo.val = o
	wmo.extensible = true
	o.self = wmo
	wmo.prototype = proto
	wmo.init()
	if len(args) > 0 {
		if arg := args[0]; arg != nil && arg != _undefined && arg != _null {
			adder := wmo.getStr("set", nil)
			adderFn := toMethod(adder)
			if adderFn == nil {
				panic(r.NewTypeError("WeakMap.set in missing"))
			}
			iter := r.getIterator(arg, nil)
			i0 := valueInt(0)
			i1 := valueInt(1)
			if adder == r.global.weakMapAdder {
				iter.iterate(func(item Value) {
					itemObj := r.toObject(item)
					k := nilSafe(itemObj.self.getIdx(i0, nil))
					v := nilSafe(itemObj.self.getIdx(i1, nil))
					wmo.m.set(r.weakMapKeyRefs(k), v)
				})
			} else {
				iter.iterate(func(item Value) {
					itemObj := r.toObject(item)
					k := nilSafe(itemObj.self.getIdx(i0, nil))
					v := nilSafe(itemObj.self.getIdx(i1, nil))
					adderFn(FunctionCall{This: o, Arguments: []Value{k, v}})
				})
			}
		}
	}
	return o
}

func (r *Runtime) createWeakMapProto(val *Object) objectImpl {
	o := newBaseObjectObj(val, r.global.ObjectPrototype, classObject)

	o._putProp("constructor", r.getWeakMap(), true, false, true)
	r.global.weakMapAdder = r.newNativeFunc(r.weakMapProto_set, "set", 2)
	o._putProp("set", r.global.weakMapAdder, true, false, true)
	o._putProp("delete", r.newNativeFunc(r.weakMapProto_delete, "delete", 1), true, false, true)
	o._putProp("has", r.newNativeFunc(r.weakMapProto_has, "has", 1), true, false, true)
	o._putProp("get", r.newNativeFunc(r.weakMapProto_get, "get", 1), true, false, true)
	o._putProp("getOrInsert", r.newNativeFunc(r.weakMapProto_getOrInsert, "getOrInsert", 2), true, false, true)
	o._putProp("getOrInsertComputed", r.newNativeFunc(r.weakMapProto_getOrInsertComputed, "getOrInsertComputed", 2), true, false, true)

	o._putSym(SymToStringTag, valueProp(asciiString(classWeakMap), false, false, true))

	return o
}

func (r *Runtime) createWeakMap(val *Object) objectImpl {
	o := r.newNativeConstructOnly(val, r.builtin_newWeakMap, r.getWeakMapPrototype(), "WeakMap", 0)

	return o
}

func (r *Runtime) getWeakMapPrototype() *Object {
	ret := r.global.WeakMapPrototype
	if ret == nil {
		ret = &Object{runtime: r}
		r.global.WeakMapPrototype = ret
		ret.self = r.createWeakMapProto(ret)
	}
	return ret
}

func (r *Runtime) getWeakMap() *Object {
	ret := r.global.WeakMap
	if ret == nil {
		ret = &Object{runtime: r}
		r.global.WeakMap = ret
		ret.self = r.createWeakMap(ret)
	}
	return ret
}
