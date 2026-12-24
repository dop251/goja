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
