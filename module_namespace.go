package goja

import (
	"github.com/dop251/goja/unistring"
)

// moduleNamespaceObject implements the ECMA-262 9.4.6 Module Namespace Exotic Object.
type moduleNamespaceObject struct {
	baseObject
	module   *moduleInstance
	exports  []unistring.String
	resolved map[unistring.String]*resolvedExport
}

func (r *Runtime) newModuleNamespaceObject(m *moduleInstance, exports []unistring.String, resolved map[unistring.String]*resolvedExport) *Object {
	v := &Object{runtime: r}
	o := &moduleNamespaceObject{
		module:   m,
		exports:  exports,
		resolved: resolved,
	}
	o.val = v
	o.class = "Module"
	o.prototype = nil
	o.extensible = false
	v.self = o
	return v
}

func (o *moduleNamespaceObject) readExport(name unistring.String) (Value, bool) {
	res, ok := o.resolved[name]
	if !ok {
		return nil, false
	}
	if res.bindingName == "*namespace*" {
		ns, err := o.val.runtime.getModuleNamespace(res.module)
		if err != nil {
			panic(err)
		}
		return ns, true
	}
	if res.module.env == nil {
		panic(o.val.runtime.newReferenceError(name))
	}
	slot := res.module.prg.localSlotMap[res.bindingName]
	if int(slot) < len(res.module.env.indirect) {
		if ib := res.module.env.indirect[slot]; ib != nil {
			v := ib.stash.values[ib.idx]
			if v == nil {
				if ib.isVar {
					return _undefined, true
				}
				panic(o.val.runtime.newReferenceError(name))
			}
			return v, true
		}
	}
	v := res.module.env.values[slot]
	if v == nil {
		if res.module.prg.localIsVar[res.bindingName] {
			return _undefined, true
		}
		panic(o.val.runtime.newReferenceError(name))
	}
	return v, true
}

func (o *moduleNamespaceObject) getStr(p unistring.String, receiver Value) Value {
	v, ok := o.readExport(p)
	if !ok {
		return nil
	}
	return v
}

func (o *moduleNamespaceObject) getIdx(p valueInt, receiver Value) Value {
	return o.getStr(p.string(), receiver)
}

func (o *moduleNamespaceObject) getSym(p *Symbol, receiver Value) Value {
	if p == SymToStringTag {
		return asciiString("Module")
	}
	return nil
}

func (o *moduleNamespaceObject) getOwnPropStr(p unistring.String) Value {
	v, ok := o.readExport(p)
	if !ok {
		return nil
	}
	return &valueProperty{
		value:        v,
		writable:     true,
		enumerable:   true,
		configurable: false,
	}
}

func (o *moduleNamespaceObject) getOwnPropIdx(p valueInt) Value {
	return o.getOwnPropStr(p.string())
}

func (o *moduleNamespaceObject) getOwnPropSym(p *Symbol) Value {
	if p == SymToStringTag {
		return &valueProperty{
			value:        asciiString("Module"),
			writable:     false,
			enumerable:   false,
			configurable: false,
		}
	}
	return nil
}

func (o *moduleNamespaceObject) hasAndGetStr(name unistring.String, receiver Value) (Value, bool) {
	v, ok := o.readExport(name)
	if !ok {
		return nil, false
	}
	return v, true
}

func (o *moduleNamespaceObject) hasAndGetIdx(idx valueInt, receiver Value) (Value, bool) {
	return o.hasAndGetStr(idx.string(), receiver)
}

func (o *moduleNamespaceObject) hasPropertyStr(p unistring.String) bool {
	_, ok := o.resolved[p]
	return ok
}

func (o *moduleNamespaceObject) hasPropertyIdx(p valueInt) bool {
	return o.hasPropertyStr(p.string())
}

func (o *moduleNamespaceObject) hasPropertySym(s *Symbol) bool {
	return s == SymToStringTag
}

func (o *moduleNamespaceObject) hasOwnPropertyStr(p unistring.String) bool {
	_, ok := o.readExport(p)
	return ok
}

func (o *moduleNamespaceObject) hasOwnPropertyIdx(p valueInt) bool {
	return o.hasOwnPropertyStr(p.string())
}

func (o *moduleNamespaceObject) hasOwnPropertySym(s *Symbol) bool {
	return s == SymToStringTag
}

func (o *moduleNamespaceObject) setOwnStr(p unistring.String, v Value, throw bool) bool {
	o.val.runtime.typeErrorResult(throw, "Cannot assign to read only property '%s' of object '[object Module]'", p)
	return false
}

func (o *moduleNamespaceObject) setOwnIdx(p valueInt, v Value, throw bool) bool {
	return o.setOwnStr(p.string(), v, throw)
}

func (o *moduleNamespaceObject) setOwnSym(p *Symbol, v Value, throw bool) bool {
	o.val.runtime.typeErrorResult(throw, "Cannot assign to read only property of object '[object Module]'")
	return false
}

func (o *moduleNamespaceObject) setForeignStr(p unistring.String, v, receiver Value, throw bool) (bool, bool) {
	return o.setOwnStr(p, v, throw), true
}

func (o *moduleNamespaceObject) setForeignIdx(p valueInt, v, receiver Value, throw bool) (bool, bool) {
	return o.setOwnIdx(p, v, throw), true
}

func (o *moduleNamespaceObject) setForeignSym(p *Symbol, v, receiver Value, throw bool) (bool, bool) {
	return o.setOwnSym(p, v, throw), true
}

func (o *moduleNamespaceObject) defineOwnPropertyStr(name unistring.String, desc PropertyDescriptor, throw bool) bool {
	curVal, ok := o.readExport(name)
	if !ok {
		o.val.runtime.typeErrorResult(throw, "Cannot define property '%s', object is not extensible", name)
		return false
	}
	if desc.Configurable == FLAG_TRUE || desc.Enumerable == FLAG_FALSE || desc.IsAccessor() || desc.Writable == FLAG_FALSE {
		o.val.runtime.typeErrorResult(throw, "Cannot redefine property: %s", name)
		return false
	}
	if desc.Value != nil && !desc.Value.SameAs(curVal) {
		o.val.runtime.typeErrorResult(throw, "Cannot redefine property: %s", name)
		return false
	}
	return true
}

func (o *moduleNamespaceObject) defineOwnPropertyIdx(name valueInt, desc PropertyDescriptor, throw bool) bool {
	return o.defineOwnPropertyStr(name.string(), desc, throw)
}

func (o *moduleNamespaceObject) defineOwnPropertySym(name *Symbol, desc PropertyDescriptor, throw bool) bool {
	if name != SymToStringTag {
		o.val.runtime.typeErrorResult(throw, "Cannot define property, object is not extensible")
		return false
	}
	if desc.Configurable == FLAG_TRUE || desc.Enumerable == FLAG_TRUE || desc.IsAccessor() || desc.Writable == FLAG_TRUE {
		o.val.runtime.typeErrorResult(throw, "Cannot redefine property")
		return false
	}
	if desc.Value != nil && !desc.Value.SameAs(asciiString("Module")) {
		o.val.runtime.typeErrorResult(throw, "Cannot redefine property")
		return false
	}
	return true
}

func (o *moduleNamespaceObject) deleteStr(name unistring.String, throw bool) bool {
	if _, ok := o.resolved[name]; ok {
		o.val.runtime.typeErrorResult(throw, "Cannot delete property '%s' of object '[object Module]'", name)
		return false
	}
	return true
}

func (o *moduleNamespaceObject) deleteIdx(idx valueInt, throw bool) bool {
	return o.deleteStr(idx.string(), throw)
}

func (o *moduleNamespaceObject) deleteSym(s *Symbol, throw bool) bool {
	if s == SymToStringTag {
		o.val.runtime.typeErrorResult(throw, "Cannot delete property of object '[object Module]'")
		return false
	}
	return true
}

func (o *moduleNamespaceObject) proto() *Object {
	return nil
}

func (o *moduleNamespaceObject) setProto(proto *Object, throw bool) bool {
	if proto == nil {
		return true
	}
	o.val.runtime.typeErrorResult(throw, "Immutable prototype object '[object Module]' cannot have its prototype set")
	return false
}

func (o *moduleNamespaceObject) isExtensible() bool {
	return false
}

func (o *moduleNamespaceObject) preventExtensions(throw bool) bool {
	return true
}

func (o *moduleNamespaceObject) export(ctx *objectExportCtx) interface{} {
	if v, exists := ctx.get(o.val); exists {
		return v
	}
	keys := o.stringKeys(false, nil)
	m := make(map[string]interface{}, len(keys))
	ctx.put(o.val, m)
	for _, itemName := range keys {
		itemNameStr := itemName.String()
		v := o.getStr(itemName.string(), nil)
		if v != nil {
			m[itemNameStr] = exportValue(v, ctx)
		} else {
			m[itemNameStr] = nil
		}
	}
	return m
}

func (o *moduleNamespaceObject) stringKeys(all bool, accum []Value) []Value {
	for _, k := range o.exports {
		if !all {
			// EnumerableOwnPropertyNames invokes [[GetOwnProperty]], triggering TDZ check
			o.readExport(k)
		}
		accum = append(accum, stringValueFromRaw(k))
	}
	return accum
}

func (o *moduleNamespaceObject) symbols(all bool, accum []Value) []Value {
	if all {
		accum = append(accum, SymToStringTag)
	}
	return accum
}

func (o *moduleNamespaceObject) keys(all bool, accum []Value) []Value {
	accum = o.stringKeys(all, accum)
	return o.symbols(all, accum)
}

type moduleNamespaceIter struct {
	exports    []unistring.String
	idx        int
	includeSym bool
	symDone    bool
}

func (it *moduleNamespaceIter) next() (propIterItem, iterNextFunc) {
	if it.idx < len(it.exports) {
		name := it.exports[it.idx]
		it.idx++
		return propIterItem{name: stringValueFromRaw(name)}, it.next
	}
	if it.includeSym && !it.symDone {
		it.symDone = true
		return propIterItem{name: SymToStringTag, enumerable: _ENUM_FALSE}, it.next
	}
	return propIterItem{}, nil
}

func (o *moduleNamespaceObject) iterateStringKeys() iterNextFunc {
	return (&moduleNamespaceIter{exports: o.exports}).next
}

func (o *moduleNamespaceObject) iterateSymbols() iterNextFunc {
	return (&moduleNamespaceIter{includeSym: true}).next
}

func (o *moduleNamespaceObject) iterateKeys() iterNextFunc {
	return (&moduleNamespaceIter{exports: o.exports, includeSym: true}).next
}
