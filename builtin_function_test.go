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
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
