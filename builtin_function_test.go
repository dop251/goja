package goja

import (
	"testing"
)

func TestHashbangInFunctionConstructor(t *testing.T) {
	const SCRIPT = `
	assert.throws(SyntaxError, function() {
		new Function("#!")
	});
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestFunctionApplyNullArgArray(t *testing.T) {
	const SCRIPT = `
	assert.sameValue(0, (function() {return arguments.length}).apply(undefined, null))
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestFunctionBindNegativeLength(t *testing.T) {
	const SCRIPT = `
	function target() {}
	Object.defineProperty(target, "length", {value: -5});
	// Zero bound arguments: max(-5 - 0, 0) === 0
	var b0 = target.bind({});
	assert.sameValue(0, b0.length, "zero bound args, integer length");

	// Additional bound arguments: max(-5 - 2, 0) === 0
	var b2 = target.bind({}, 1, 2);
	assert.sameValue(0, b2.length, "two bound args, integer length");

	// Fractional negative length is truncated toward zero before clamping.
	function target2() {}
	Object.defineProperty(target2, "length", {value: -5.7});
	var bf = target2.bind({});
	assert.sameValue(0, bf.length, "zero bound args, float length");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestAsyncFunctionPrototypeConstructor(t *testing.T) {
	const SCRIPT = `
	const AsyncFunction = Object.getPrototypeOf(async function() {}).constructor;
	const desc = Object.getOwnPropertyDescriptor(AsyncFunction.prototype, "constructor");
	assert.sameValue(desc.value, AsyncFunction, "value");
	assert.sameValue(desc.writable, false, "writable");
	assert.sameValue(desc.enumerable, false, "enumerable");
	assert.sameValue(desc.configurable, true, "configurable");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestApplyArrayChangedByCallee(t *testing.T) {
	const SCRIPT = `
	let a;
	function args(first, ...rest) {
		a = [{valueOf() { a.length = 0; return first; }}, ...rest];
		return a;
	}
	assert.sameValue(Math.max.apply(null, args(1, 2, 3)), 3);
	assert.sameValue(Reflect.apply(Math.max, null, args(1, 2, 3)), 3);
	assert.sameValue(Reflect.construct(Date, args(2000, 5, 7)).getTime(), new Date(2000, 5, 7).getTime());

	class Field {
		f = a.length = 0;
		constructor(...args) { this.args = args; }
	}
	assert(compareArray(Reflect.construct(Field, args(1, 2, 3)).args.slice(1), [2, 3]), "field");
	assert(compareArray(Reflect.construct(class extends Field {}, args(1, 2, 3)).args.slice(1), [2, 3]), "derived");
	
	const newTarget = Object.defineProperty(function() {}.bind(), "prototype", {get() { a.length = 0; }});
	const res = Reflect.construct(function(...args) { this.args = args; }, args(1, 2, 3), newTarget);
	assert(compareArray(res.args.slice(1), [2, 3]), "newTarget");
	
	class Default {
		constructor(first, second = a.length = 0, ...rest) { this.args = [second, ...rest]; }
	}
	assert(compareArray(Reflect.construct(Default, args(1, undefined, 3)).args, [0, 3]), "default value");
	class Super extends Default {
		constructor(...args) { a.length = 0; super(...args); }
	}
	assert(compareArray(Reflect.construct(Super, args(1, 2, 3)).args, [2, 3]), "super");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestApplyArrayMutatorsDoNotChangeArguments(t *testing.T) {
	const SCRIPT = `
	function makeArgs(mutator) {
		const a = new Array(3);
		a[0] = {valueOf() { mutator(a); return 65; }};
		a[1] = 66;
		a[2] = 67;
		Object.setPrototypeOf(a, null);
		return a;
	}
	function call(mutator) {
		return String.fromCharCode.apply(null, makeArgs(mutator));
	}
	assert.sameValue(call(a => Array.prototype.fill.call(a, 0)), "ABC", "fill");
	assert.sameValue(call(a => Array.prototype.copyWithin.call(a, 0, 1)), "ABC", "copyWithin");
	assert.sameValue(call(a => Array.prototype.reverse.call(a)), "ABC", "reverse");
	assert.sameValue(call(a => Array.prototype.sort.call(a)), "ABC", "sort");
	assert.sameValue(call(a => Array.prototype.pop.call(a)), "ABC", "pop");
	assert.sameValue(call(a => Array.prototype.shift.call(a)), "ABC", "shift");
	assert.sameValue(call(a => Array.prototype.unshift.call(a, 9)), "ABC", "unshift");
	assert.sameValue(call(a => Array.prototype.splice.call(a, 0, 1)), "ABC", "splice delete");
	assert.sameValue(call(a => Array.prototype.splice.call(a, 1, 0, 9)), "ABC", "splice insert");
	assert.sameValue(call(a => Array.prototype.push.call(a, 9)), "ABC", "push");
	assert.sameValue(call(a => delete a[2]), "ABC", "delete");
	assert.sameValue(call(a => a[1] = 99), "ABC", "set element");
	assert.sameValue(call(a => Object.defineProperty(a, "1", {value: 99})), "ABC", "defineProperty");

	assert.sameValue(Reflect.apply(String.fromCharCode, null,
		makeArgs(a => Array.prototype.fill.call(a, 0))), "ABC", "Reflect.apply");
	assert.sameValue(Reflect.construct(Date,
		makeArgs(a => Array.prototype.fill.call(a, 0))).getTime(),
		new Date(65, 66, 67).getTime(), "Reflect.construct");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestFunctionCtorSeparateParsing(t *testing.T) {
	const SCRIPT = `
	const AsyncFunction = (async function() {}).constructor;
	const GeneratorFunction = (function*() {}).constructor;

	for (const F of [Function, AsyncFunction, GeneratorFunction]) {
		for (const args of [
			["/*", "*/){"],
			["a, b", "/*", "*/){"],
			["a = ` + "`" + `", "` + "`" + `){"],
			["a){ return function(b", "}"],
			["a){}, function(b", ""],
			["}, function() {"],
			["}); globalThis.executed = true; (function() {"],
			["}) //"],
		]) {
			assert.throws(SyntaxError, function() {
				F(...args);
			}, F.name + ": " + JSON.stringify(args));
		}
	}
	assert.sameValue(typeof executed, "undefined");

	assert.sameValue(Function("a = 1 //", "return a")(), 1);
	assert.sameValue(Function("a /* first */, b", "/* c */ d", "return a + b + d //")(1, 2, 3), 6);
	assert.sameValue(Function("a = ')'", "return a + '})'")(), ")})");
	assert.sameValue(Function("ä = '\u{1F600}'", "return ä + '\uD800é'")(), "\u{1F600}\uD800é");
	assert.sameValue(Function("-->")(), undefined);
	assert.sameValue(Function()(), undefined);
	assert.sameValue(GeneratorFunction("a", "yield a")(1).next().value, 1);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
