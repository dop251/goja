package goja

import (
	"bytes"
	"fmt"
	"math/bits"
	"testing"
)

/*
func TestArrayBufferNew(t *testing.T) {
	const SCRIPT = `
	var b = new ArrayBuffer(16);
	b.byteLength;
	`

	testScript(SCRIPT, intToValue(16), t)
}
*/

func TestArrayBufferSetUint32(t *testing.T) {
	vm := New()
	b := vm._newArrayBuffer(vm.global.ArrayBufferPrototype, nil)
	b.data = make([]byte, 4)
	b.setUint32(0, 0xCAFEBABE, bigEndian)

	i := b.getUint32(0, bigEndian)
	if i != 0xCAFEBABE {
		t.Fatal(i)
	}
	i = b.getUint32(0, littleEndian)
	if i != 0xBEBAFECA {
		t.Fatal(i)
	}

	b.setUint32(0, 0xBEBAFECA, littleEndian)
	i = b.getUint32(0, bigEndian)
	if i != 0xCAFEBABE {
		t.Fatal(i)
	}
}

func TestArrayBufferSetInt32(t *testing.T) {
	vm := New()
	b := vm._newArrayBuffer(vm.global.ArrayBufferPrototype, nil)
	b.data = make([]byte, 4)
	b.setInt32(0, -42, littleEndian)
	if v := b.getInt32(0, littleEndian); v != -42 {
		t.Fatal(v)
	}

	b.setInt32(0, -42, bigEndian)
	if v := b.getInt32(0, bigEndian); v != -42 {
		t.Fatal(v)
	}
}

func TestNewUint8Array(t *testing.T) {
	const SCRIPT = `
	var a = new Uint8Array(1);
	a[0] = 42;
	a.byteLength === 1 && a.length === 1 && a[0] === 42;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestNewUint16Array(t *testing.T) {
	const SCRIPT = `
	var a = new Uint16Array(1);
	a[0] = 42;
	a.byteLength === 2 && a.length === 1 && a[0] === 42;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestTypedArraysSpeciesConstructor(t *testing.T) {
	const SCRIPT = `
    'use strict';
    function MyArray() {
        var NewTarget = this.__proto__.constructor;
        return Reflect.construct(Uint16Array, arguments, NewTarget);
    }
    MyArray.prototype = Object.create(Uint16Array.prototype, {
        constructor: {
            value: MyArray,
            writable: true,
            configurable: true
        }
    });
    var a = new MyArray(1);
    Object.defineProperty(MyArray, Symbol.species, {value: Uint8Array, configurable: true});
    a[0] = 32767;
    var b = a.filter(function() {
        return true;
    });
	if (a[0] !== 32767) {
		throw new Error("a[0]=" + a[0]); 
	}
	if (!(b instanceof Uint8Array)) {
		throw new Error("b instanceof Uint8Array");
	}
	if (b[0] != 255) {
		throw new Error("b[0]=" + b[0]);
	}
	`

	testScript(SCRIPT, _undefined, t)
}

func TestTypedArrayFromArrayBuffer(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(2);
	var a16 = new Uint16Array(buf);
	if (!(a16 instanceof Uint16Array)) {
		throw new Error("a16 is not an instance");
	}
	if (a16.buffer !== buf) {
		throw new Error("a16.buffer !== buf");
	}
	if (a16.length !== 1) {
		throw new Error("a16.length=" + a16.length);
	}
	var a8 = new Uint8Array(buf);
	a8.fill(0xAA);
	if (a16[0] !== 0xAAAA) {
		throw new Error("a16[0]=" + a16[0]);
	}
	`

	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetOverlapDifSize(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(4);
	var src = new Uint8Array(buf, 1, 2);
	src[0] = 1;
	src[1] = 2;
	var dst = new Uint16Array(buf);
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetOverlapDifSize2(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(4);
	var src = new Uint8Array(buf, 0, 2);
	src[0] = 1;
	src[1] = 2;
	var dst = new Uint16Array(buf);
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetOverlapDifSize3(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(8);
	var src = new Uint8Array(buf, 2, 4);
	src[0] = 1;
	src[1] = 2;
	src[2] = 3;
	src[3] = 4;
	var dst = new Uint16Array(buf);
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2 || dst[2] !== 3 || dst[3] !== 4) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetOverlapDifSize4(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(10);
	var dst = new Uint8Array(buf, 2, 5);
	var src = new Uint16Array(buf);
	src[0] = 1;
	src[1] = 2;
	src[2] = 3;
	src[3] = 4;
	src[4] = 5;
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2 || dst[2] !== 3 || dst[3] !== 4 || dst[4] !== 5) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetNoOverlapDifSizeForward(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(10);
	var dst = new Uint8Array(buf, 7, 2);
	var src = new Uint16Array(buf, 0, 2);
	src[0] = 1;
	src[1] = 2;
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2 || src[0] !== 1 || src[1] !== 2) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetNoOverlapDifSizeBackward(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(10);
	var dst = new Uint8Array(buf, 0, 2);
	var src = new Uint16Array(buf, 6, 2);
	src[0] = 1;
	src[1] = 2;
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2 || src[0] !== 1 || src[1] !== 2) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySetNoOverlapDifSizeDifBuffers(t *testing.T) {
	const SCRIPT = `
	var dstBuf = new ArrayBuffer(1024);
	var dst = new Uint8Array(dstBuf, 0, 2);
	var src = new Uint16Array(2);
	src[0] = 1;
	src[1] = 2;
	dst.set(src);
	if (dst[0] !== 1 || dst[1] !== 2 || src[0] !== 1 || src[1] !== 2) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySliceSameType(t *testing.T) {
	const SCRIPT = `
	var src = Uint8Array.of(1,2,3,4);
	var dst = src.slice(1, 3);
	if (dst.length !== 2 || dst[0] !== 2 || dst[1] !== 3) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySliceDifType(t *testing.T) {
	const SCRIPT = `
	var src = Uint8Array.of(1,2,3,4);
	Object.defineProperty(Uint8Array, Symbol.species, {value: Uint16Array, configurable: true});
	var dst = src.slice(1, 3);
	if (!(dst instanceof Uint16Array)) {
		throw new Error("wrong dst type: " + dst);
	}
	if (dst.length !== 2 || dst[0] !== 2 || dst[1] !== 3) {
		throw new Error("dst: " + dst.join(","));
	}	
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySortComparatorReturnValueFloats(t *testing.T) {
	const SCRIPT = `
	var a = Float64Array.of(
		5.97,
		9.91,
		4.13,
		9.28,
		3.29
	);
	a.sort( function(a, b) { return a - b; } );
	for (var i = 1; i < a.length; i++) {
		if (a[i] < a[i-1]) {
			throw new Error("Array is not sorted: " + a);
		}
	}
	`
	testScript(SCRIPT, _undefined, t)
}

func TestTypedArraySortComparatorReturnValueNegZero(t *testing.T) {
	const SCRIPT = `
	// sorts by the tens in descending order; the result is -0 for equal ones, which must keep their order
	const a = new Uint8Array([12, 25, 11, 21]);
	const compare = (a, b) => -(Math.trunc(a / 10) - Math.trunc(b / 10));
	assert.sameValue(a.toSorted(compare).join(), "25,21,12,11", "toSorted");
	assert.sameValue(a.sort(compare).join(), "25,21,12,11", "sort");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestInt32ArrayNegativeIndex(t *testing.T) {
	const SCRIPT = `
	new Int32Array()[-1] === undefined;
	`

	testScript(SCRIPT, valueTrue, t)
}

func TestTypedArrayDeleteUnconfigurable(t *testing.T) {
	const SCRIPT = `
	try {
		(function() {
			'use strict';
			delete Uint8Array.prototype.BYTES_PER_ELEMENT;
		})();
	} catch(e) {
		if (!(e instanceof TypeError)) {
			throw e;
		}
		if (!e.message.startsWith("Cannot delete property")) {
			throw e;
		}
	}
	`

	testScript(SCRIPT, _undefined, t)
}

func TestTypedArrayExportToBytes(t *testing.T) {
	const SCRIPT = `
	const arr = new Uint16Array(10);
	arr[2] = 0xFFFF; // make sure it's not affected by the platform endianness
	arr.subarray(2, 4);
	`
	vm := New()
	v, err := vm.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	var b []byte
	err = vm.ExportTo(v, &b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, []byte{0xFF, 0xFF, 0, 0}) {
		t.Fatal("unexpected value", b)
	}
}

func TestDataViewExportToBytes(t *testing.T) {
	const SCRIPT = `
	const arr = new Uint16Array(10);
	arr[2] = 0xFFFF;
	new DataView(arr.buffer, 4, 4);
	`
	vm := New()
	v, err := vm.RunString(SCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	var b []byte
	err = vm.ExportTo(v, &b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, []byte{0xFF, 0xFF, 0, 0}) {
		t.Fatal("unexpected value", b)
	}
}

func TestTypedArraySubarraySet(t *testing.T) {
	const SCRIPT = `
	const u = new Uint8Array(4)
	const s = u.subarray(1, 4);
	s.set([1,2,3], 0);
	if (s.length !== 3) {
		throw new Error("s.length=" + s.length + ", expected 3");
	}
	if (s[0] !== 1 || s[1] !== 2 || s[2] !== 3) {
		throw new Error("s=[" + s.join(",") + "], expected [1,2,3]");
	}
	`

	testScript(SCRIPT, _undefined, t)
}

func TestTypedArrayWithOffset(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(16);
	var src = new Uint8Array(buf, 4, 4);
	src[0] = 10; src[1] = 20; src[2] = 30; src[3] = 40;
	var result = src.with(1, 99);
	result[0] === 10 && result[1] === 99 && result[2] === 30 && result[3] === 40
		&& result.length === 4 && src[1] === 20;
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestTypedArrayToReversedOffset(t *testing.T) {
	const SCRIPT = `
	var buf = new ArrayBuffer(16);
	var src = new Uint8Array(buf, 4, 4);
	src[0] = 10; src[1] = 20; src[2] = 30; src[3] = 40;
	var result = src.toReversed();
	result[0] === 40 && result[1] === 30 && result[2] === 20 && result[3] === 10
		&& result.length === 4 && src[0] === 10;
	`
	testScript(SCRIPT, valueTrue, t)
}

func TestTypedArraySliceEvilSpecies(t *testing.T) {
	// If typedArraySpeciesCreate() returns an array with non-zero offset, the offset must be taken into account
	// by the slice() method.
	const SCRIPT = `
	let count = 0;
	class EvilArray extends Uint8Array {
		constructor(length) {
			super(length);
			if (++count === 1) {
				return;
			}
			const buf = new ArrayBuffer(length+1);
			const ret = new Uint8Array(buf, 1, length);
			Object.setPrototypeOf(ret, EvilArray.prototype);
			return ret;
		}
	}

	const a = new EvilArray(2);
	a[0] = 1;
	a[1] = 2;

	a.slice(1, 2)[0];
	`
	testScript(SCRIPT, intToValue(2), t)
}

func TestTypedArraySliceEvilSpecies1(t *testing.T) {
	// If typedArraySpeciesCreate() returns an array with non-zero offset and different type, the offset must be taken into account
	// by the slice() method.
	const SCRIPT = `
	let count = 0;
	class EvilArray extends Uint8Array {
		constructor(length) {
			super(length);
			if (++count === 1) {
				return;
			}
			const buf = new ArrayBuffer((length+1)*2);
			const ret = new Uint16Array(buf, 2, length);
			Object.setPrototypeOf(ret, EvilArray.prototype);
			return ret;
		}
	}

	const a = new EvilArray(2);
	a[0] = 1;
	a[1] = 2;

	a.slice(1, 2)[0];
	`
	testScript(SCRIPT, intToValue(2), t)
}

func TestTypedArrayMapEvilSpecies(t *testing.T) {
	// If typedArraySpeciesCreate() returns an array with non-zero offset, the offset must be taken into account
	// by the map() method.
	const SCRIPT = `
	let count = 0;
	class EvilArray extends Uint8Array {
		constructor(length) {
			super(length);
			if (++count === 1) {
				return;
			}
			const buf = new ArrayBuffer(length+1);
			const ret = new Uint8Array(buf, 1, length);
			Object.setPrototypeOf(ret, EvilArray.prototype);
			return ret;
		}
	}

	const a = new EvilArray(2);
	a[0] = 1;
	a[1] = 2;

	a.map(x => x)[0];
	`
	testScript(SCRIPT, intToValue(1), t)
}

func TestTypedArrayFilterEvilSpecies(t *testing.T) {
	// If typedArraySpeciesCreate() returns an array with non-zero offset, the offset must be taken into account
	// by the filter() method.
	const SCRIPT = `
	class Evil extends Uint8Array {
	  static get [Symbol.species]() {
		return function (len) { return new Uint8Array(new ArrayBuffer(len + 2), 2, len); };
	  }
	}

	assert(compareArray(new Evil([10,11,12,13,14,15]).filter(x => x % 2 === 0), [10,12,14]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterDetachedValues(t *testing.T) {
	for _, name := range []string{"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array", "Float16Array", "Float32Array", "Float64Array", "BigInt64Array", "BigUint64Array"} {
		t.Run(name, func(t *testing.T) {
			for _, mode := range []string{"all", "defined only", "undefined only", "none"} {
				t.Run(mode, func(t *testing.T) {
					script := fmt.Sprintf(`
      const C = %s;
      const big = C === BigInt64Array || C === BigUint64Array;
      const a = new C(big ? [5n, 7n, 9n] : [5, 7, 9]);
      let calls = 0;
      let result, error;
      try {
       result = a.filter((v, i, o) => {
        assert.sameValue(o, a);
        assert.sameValue(i, calls++);
        assert.sameValue(v, i === 0 ? (big ? 5n : 5) : undefined);
        if (i === 0) a.buffer.transfer();
        const mode = %q;
        return mode === 'all' || (mode === 'defined only' && i === 0) || (mode === 'undefined only' && i > 0);
       });
      } catch (e) { error = e; }
      assert.sameValue(calls, 3, 'callbacks finish before conversion');
      const missing = %q === 'all' || %q === 'undefined only';
      if (big && missing) {
       assert(error instanceof TypeError, 'undefined must not become 0n');
      } else {
       if (error) throw error;
       const defined = %q === 'all' || %q === 'defined only';
       assert.sameValue(result.length, (defined ? 1 : 0) + (missing ? 2 : 0));
       if (defined) assert.sameValue(result[0], big ? 5n : 5, 'capture before callback detaches');
       if (missing) {
        const expected = C === Float16Array || C === Float32Array || C === Float64Array ? NaN : 0;
        assert.sameValue(result[result.length - 1], expected, 'convert undefined');
       }
      }
     `, name, mode, mode, mode, mode, mode)
					testScriptWithTestLib(script, _undefined, t)
				})
			}
		})
	}
}

func TestTypedArrayFilterDetachedSpecies(t *testing.T) {
	const SCRIPT = `
 const a = new Float64Array([3, 4, 5]);
 const log = [];
 a.constructor = {[Symbol.species]: function(n) {
  log.push('species:' + n);
  return new Float32Array(n);
 }};
 const result = a.filter((v, i) => { log.push('callback:' + i); if (i === 0) a.buffer.transfer(); return true; });
 assert.sameValue(String(result), '3,NaN,NaN');
 assert.sameValue(log.join(','), 'callback:0,callback:1,callback:2,species:3');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterDetachedBigIntConversionOrder(t *testing.T) {
	const SCRIPT = `
 const a = new BigInt64Array([3n, 4n, 5n]);
 const log = [];
 let result;
 a.constructor = {[Symbol.species]: function(n) {
  log.push('species:' + n);
  result = new BigInt64Array(n);
  return result;
 }};
 assert.throws(TypeError, () => a.filter((v, i) => { log.push('callback:' + i); if (i === 0) a.buffer.transfer(); return true; }));
 assert.sameValue(log.join(','), 'callback:0,callback:1,callback:2,species:3');
 assert.sameValue(result[0], 3n, 'write the captured first value before failing on undefined');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterDetachedOffsetSpecies(t *testing.T) {
	const SCRIPT = `
 const a = new Float64Array(new Float64Array([99, 2, 4, 6, 99]).buffer, 8, 3);
 a.constructor = {[Symbol.species]: function(n) { return new Float64Array(new ArrayBuffer((n + 2) * 8), 8, n); }};
 const b = a.filter((v, i) => { if (i === 0) a.buffer.transfer(); return i !== 1; });
 assert.sameValue(b.byteOffset, 8);
 assert.sameValue(String(b), '2,NaN');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterDetachedIntegerSpecies(t *testing.T) {
	const SCRIPT = `
 const a = new Float64Array([3, 4]);
 a.constructor = {[Symbol.species]: Int32Array};
 const b = a.filter((v, i) => { if (i === 0) a.buffer.transfer(); return true; });
 assert.sameValue(String(b), '3,0');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterDetachedSpeciesError(t *testing.T) {
	const SCRIPT = `
 const a = new BigInt64Array([3n, 4n]);
 const log = [];
 Object.defineProperty(a, 'constructor', {get() { log.push('species'); throw 'constructor failure'; }});
 let caught;
 try { a.filter((v, i) => { log.push(i); if (i === 0) a.buffer.transfer(); return true; }); } catch (e) { caught = e; }
 assert.sameValue(caught, 'constructor failure');
 assert.sameValue(log.join(','), '0,1,species');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFilterCaptureBeforeCallback(t *testing.T) {
	const SCRIPT = `
 const a = new Float64Array([3, 4, 5]);
 const b = a.filter((v, i) => { a[i] = 99; if (i === 2) a.buffer.transfer(); return true; });
 assert.sameValue(String(b), '3,4,5');
 `
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestToSortedSubarray(t *testing.T) {
	const SCRIPT = `
	var base = new Uint8Array([9,8,7,6,5,4,3,2,1,0]);
	var view = base.subarray(3);          // = [6,5,4,3,2,1,0]
	assert(compareArray(view.toSorted(), [0,1,2,3,4,5,6]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFromPrimitive(t *testing.T) {
	const SCRIPT = `
	assert(compareArray(Uint8Array.from("123"), [1, 2, 3]), "string");
	assert(compareArray(Uint16Array.from("abc", c => c.charCodeAt(0)), [97, 98, 99]), "string, mapFn");
	assert.sameValue(Uint8Array.from(5).length, 0, "number");

	var receiver;
	Object.defineProperty(Number.prototype, Symbol.iterator, {
		value: function() {
			"use strict";
			receiver = this;
			return [7][Symbol.iterator]();
		}
	});
	assert(compareArray(Uint8Array.from(5), [7]), "number, iterator");
	assert.sameValue(receiver, 5, "iterator receiver");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayBufferTransfer(t *testing.T) {
	const SCRIPT = `
var buf = new Uint8Array([1, 2, 3, 4]).buffer;
var ta = new Uint8Array(buf);
var grown = buf.transfer(6);
assert(buf.detached, "source is detached");
assert.sameValue(buf.byteLength, 0, "source byteLength");
assert.sameValue(ta.length, 0, "view on the source");
assert(!grown.detached, "result is not detached");
assert(compareArray(new Uint8Array(grown), [1, 2, 3, 4, 0, 0]), "grown contents");

var shrunk = grown.transferToFixedLength(2);
assert(compareArray(new Uint8Array(shrunk), [1, 2]), "shrunk contents");
assert.sameValue(shrunk.transfer().byteLength, 2, "default length");
assert.throws(TypeError, function() { shrunk.transfer(); }, "detached source");
`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestArrayBufferTransferFromGo(t *testing.T) {
	vm := New()
	data := []byte{1, 2, 3}
	ab := vm.NewArrayBuffer(data)
	vm.Set("ab", ab)
	v, err := vm.RunString(`ab.transfer()`)
	if err != nil {
		t.Fatal(err)
	}
	if !ab.Detached() || ab.Bytes() != nil {
		t.Fatal("source ArrayBuffer is not detached")
	}
	b := v.Export().(ArrayBuffer).Bytes()
	if !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Fatalf("unexpected contents: %v", b)
	}
	if &b[0] != &data[0] {
		t.Fatal("the data was copied instead of being transferred")
	}
}

func TestTypedArraySearchNegativeZero(t *testing.T) {
	const SCRIPT = `
	[Float32Array, Float64Array].forEach(function(TA) {
		const name = TA.name;
		const a = new TA([-0, 1]);
		assert.sameValue(a.includes(0), true, name + " includes 0");
		assert.sameValue(a.includes(-0), true, name + " includes -0");
		assert.sameValue(a.indexOf(0), 0, name + " indexOf 0");
		assert.sameValue(a.indexOf(-0), 0, name + " indexOf -0");
		assert.sameValue(a.lastIndexOf(0), 0, name + " lastIndexOf 0");
		assert.sameValue(a.lastIndexOf(-0), 0, name + " lastIndexOf -0");
		assert.sameValue(new TA([-0, 0]).indexOf(0), 0, name + " indexOf first of -0, +0");
		assert.sameValue(new TA([-0, 0]).lastIndexOf(-0), 1, name + " lastIndexOf last of -0, +0");
		assert.sameValue(a.includes(2), false, name + " includes 2");
		assert.sameValue(a.includes(0, 1), false, name + " includes 0 after fromIndex");
		assert.sameValue(new TA([1, -0]).lastIndexOf(0, 0), -1, name + " lastIndexOf 0 before fromIndex");
		assert.sameValue(new TA([NaN]).includes(NaN), true, name + " includes NaN");
		assert.sameValue(new TA([NaN]).indexOf(NaN), -1, name + " indexOf NaN");
	});
	const i = new Int8Array([0]);
	assert.sameValue(i.includes(-0), true, "Int8Array includes -0");
	assert.sameValue(i.indexOf(-0), 0, "Int8Array indexOf -0");
	assert.sameValue(i.lastIndexOf(-0), 0, "Int8Array lastIndexOf -0");
	assert.sameValue(new BigInt64Array([0n]).includes(0n), true, "BigInt64Array includes 0n");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func testTypedArrayDetachScript(t *testing.T, name, script string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("typed array operation accessed a detached buffer: %v", r)
			}
		}()
		testScript(script, _undefined, t)
	})
}

func TestTypedArrayDetach(t *testing.T) {
	testTypedArrayDetachScript(t, "map", `
		let cur = new ArrayBuffer(64);
		const d = new Uint8Array(cur, 0, 4), z = new Uint8Array(4);
		z.constructor = {[Symbol.species]: function(){ return d }};
		void z.map((_, i) => { if (i === 0) cur.transfer(); return 0x41 + i });
	`)

	testTypedArrayDetachScript(t, "from array-like getter", `
		let victim;
		function C(n){ victim = new Uint8Array(n); return victim; }
		const src = {length: 1, get 0(){ victim.buffer.transfer(); return 1; }};
		void Uint8Array.from.call(C, src);
	`)

	testTypedArrayDetachScript(t, "from array-like map", `
		let victim;
		function C(n){ victim = new Uint8Array(n); return victim; }
		void Uint8Array.from.call(C, {length: 1, 0: 0}, () => {
			victim.buffer.transfer();
			return 1;
		});
	`)

	testTypedArrayDetachScript(t, "from iterable value conversion", `
		let victim, transferred;
		function C(n){ victim = new Uint8Array(n); return victim; }
		const value = {valueOf(){ transferred = victim.buffer.transfer(); return 0x41; }};
		void Uint8Array.from.call(C, [value]);
		if (new Uint8Array(transferred)[0] !== 0) {
			throw new Error("detached view wrote into the transferred buffer");
		}
	`)

	testTypedArrayDetachScript(t, "of value conversion", `
		let victim, transferred;
		function C(n){ victim = new Uint8Array(n); return victim; }
		const value = {valueOf(){ transferred = victim.buffer.transfer(); return 0x41; }};
		void Uint8Array.of.call(C, value);
		if (new Uint8Array(transferred)[0] !== 0) {
			throw new Error("detached view wrote into the transferred buffer");
		}
	`)
}

func TestTypedArrayMixBigInt(t *testing.T) {
	const SCRIPT = `
	// The element type must be determined from the actual typed array, not
	// from the configurable constructor "name" property.
	Object.defineProperty(Uint16Array, "name", {configurable: true, get(){
		throw new Error("name getter called");
	}});
	Object.defineProperty(BigUint64Array, "name", {configurable: true, get(){
		throw new Error("name getter called");
	}});

	assert.throws(TypeError, function() { new Uint8Array(new BigInt64Array(1)); }, "BigInt source, Number target");
	assert.throws(TypeError, function() { new BigInt64Array(new Uint8Array(1)); }, "Number source, BigInt target");
	assert.throws(TypeError, function() { new Uint8Array(1).set(new BigInt64Array(1)); }, "BigInt source, Number target (set)");
	assert.throws(TypeError, function() { new BigInt64Array(1).set(new Uint8Array(1)); }, "Number source, BigInt target (set)");

	assert.sameValue(new Uint8Array(new Uint16Array([1, 2]))[0], 1, "Number source, Number target");
	assert.sameValue(new BigInt64Array(new BigUint64Array([1n]))[0], 1n, "BigInt source, BigInt target");

	class MyBig extends BigInt64Array {}
	assert.sameValue(new MyBig(new BigUint64Array([1n]))[0], 1n, "BigInt source, BigInt subclass target");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayFromWithHoles(t *testing.T) {
	const SCRIPT = `
	assert(compareArray(Uint8Array.from({ length: 1 }, Boolean), [0]), "Boolean");
	assert(compareArray(Uint8Array.from({ length: 1 }, Number), [0]), "Uint8Array Number");
	assert(Number.isNaN(Float64Array.from({ length: 1 }, Number)[0]), "Float64Array Number");
	assert(compareArray(Uint8Array.from({ length: 1 }, eval), [0]), "eval");
	assert(compareArray(Uint8Array.from({ length: 1 }, String.fromCharCode), [0]), "String.fromCharCode");
	assert(compareArray(Uint8Array.from({ length: 1 }, String), [0]), "String");
	assert(compareArray(Uint8Array.from([,], Boolean), [0]), "sparse array Boolean");
	assert(compareArray(new Uint8Array({ length: 1 }), [0]), "constructor array-like hole");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)

	vm := New()
	vm.Set("nilReturner", func(call FunctionCall) Value {
		return nil
	})
	for _, script := range []string{
		`Uint8Array.from({ length: 1 }, nilReturner)`,
		`Uint8Array.from([1], nilReturner)`,
		`Float64Array.from({ length: 1 }, nilReturner)`,
		`Float64Array.from([1], nilReturner)`,
	} {
		v, err := vm.RunString(script)
		if err != nil {
			t.Fatalf("%s failed: %v", script, err)
		}
		if v == nil {
			t.Fatalf("%s returned nil", script)
		}
	}
}

func TestTypedArrayOfNilArgument(t *testing.T) {
	vm := New()
	for _, tc := range []struct {
		ctor string
		want string
	}{
		{"Uint8Array", "0,2"},
		{"Float64Array", "NaN,2"},
	} {
		ctor := vm.Get(tc.ctor)
		ofVal, err := vm.RunString(tc.ctor + `.of`)
		if err != nil {
			t.Fatal(err)
		}
		ofFn, ok := AssertFunction(ofVal)
		if !ok {
			t.Fatalf("%s.of is not callable", tc.ctor)
		}
		res, err := ofFn(ctor, nil, intToValue(2))
		if err != nil {
			t.Fatalf("%s.of(nil, 2) returned error: %v", tc.ctor, err)
		}
		if res.String() != tc.want {
			t.Fatalf("%s.of(nil, 2) = %q, want %q", tc.ctor, res.String(), tc.want)
		}
	}
}

func TestTypedArrayDetachedFindAndForEach(t *testing.T) {
	const SCRIPT = `
	{
		const a = new Uint8Array([1, 2]);
		const seen = [];
		const res = a.find((v, i) => {
			seen.push(v);
			if (i === 0) {
				a.buffer.transfer();
				return false;
			}
			return true;
		});
		assert.sameValue(res, undefined, "find detached return");
		assert.sameValue(seen.length, 2, "find seen length");
		assert.sameValue(seen[0], 1, "find seen[0]");
		assert.sameValue(seen[1], undefined, "find seen[1]");
	}
	{
		const a = new Uint8Array([1, 2]);
		const seen = [];
		const res = a.findLast((v, i) => {
			seen.push(v);
			if (i === 1) {
				a.buffer.transfer();
				return false;
			}
			return true;
		});
		assert.sameValue(res, undefined, "findLast detached return");
		assert.sameValue(seen.length, 2, "findLast seen length");
		assert.sameValue(seen[0], 2, "findLast seen[0]");
		assert.sameValue(seen[1], undefined, "findLast seen[1]");
	}
	{
		const a = new Uint8Array([1, 2]);
		const seen = [];
		a.forEach((v, i) => {
			seen.push(v);
			if (i === 0) {
				a.buffer.transfer();
			}
		});
		assert.sameValue(seen.length, 2, "forEach seen length");
		assert.sameValue(seen[0], 1, "forEach seen[0]");
		assert.sameValue(seen[1], undefined, "forEach seen[1]");
	}
	// Ensure detached find/findLast returns undefined (not raw nil) to native consumers.
	{
		const a = new Uint8Array([1, 2]);
		assert.sameValue([1].findIndex(Uint8Array.prototype.find.bind(a, (v, i) => {
			if (i === 0) {
				a.buffer.transfer();
				return false;
			}
			return true;
		})), -1, "find detached native consumer");
	}
	{
		const a = new Uint8Array([1, 2]);
		assert.sameValue([1].findIndex(Uint8Array.prototype.findLast.bind(a, (v, i) => {
			if (i === 1) {
				a.buffer.transfer();
				return false;
			}
			return true;
		})), -1, "findLast detached native consumer");
	}
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)

	vm := New()
	for _, tc := range []struct {
		name   string
		method string
		detach int
	}{
		{"find", "find", 0},
		{"findLast", "findLast", 1},
	} {
		vm.Set("detachIdx", tc.detach)
		ta, err := vm.RunString(`new Uint8Array([1, 2])`)
		if err != nil {
			t.Fatal(err)
		}
		vm.Set("ta", ta)
		pred, err := vm.RunString(`(v, i) => { if (i === detachIdx) { ta.buffer.transfer(); return false; } return true; }`)
		if err != nil {
			t.Fatal(err)
		}
		fnVal, err := vm.RunString(`Uint8Array.prototype.` + tc.method)
		if err != nil {
			t.Fatal(err)
		}
		fn, ok := AssertFunction(fnVal)
		if !ok {
			t.Fatalf("%s is not callable", tc.method)
		}
		res, err := fn(ta, pred)
		if err != nil {
			t.Fatalf("%s returned error: %v", tc.name, err)
		}
		if !IsUndefined(res) {
			t.Fatalf("%s on detached buffer returned %#v, want undefined", tc.name, res)
		}
	}
}

func TestTypedArrayLengthOverflow32Bit(t *testing.T) {
	if bits.UintSize != 32 {
		t.Skip("requires a 32-bit int")
	}
	const SCRIPT = `
	assert.throws(RangeError, function() {
		new Uint32Array(1073741825);
	});
	assert.throws(RangeError, function() {
		new Uint32Array(1073741824);
	});
	assert.throws(RangeError, function() {
		new Float64Array(536870913);
	});
	assert.throws(RangeError, function() {
		new Uint32Array(new ArrayBuffer(4), 0, 1073741825);
	});
	assert.throws(RangeError, function() {
		new Uint8Array(new ArrayBuffer(2), 2, 2147483646);
	});
	assert.sameValue(new Uint32Array(new ArrayBuffer(4), 0, 1).length, 1);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestDataViewLengthOverflow32Bit(t *testing.T) {
	if bits.UintSize != 32 {
		t.Skip("requires a 32-bit int")
	}
	const SCRIPT = `
	assert.throws(RangeError, function() {
		new DataView(new ArrayBuffer(16), 2, 2147483646);
	});
	const ab = new ArrayBuffer(16);
	assert.sameValue(new DataView(ab, 2, 14).byteLength, 14);
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestTypedArrayCopyWithinStaysInView(t *testing.T) {
	const SCRIPT = `
	const buf = new ArrayBuffer(8);
	const all = new Uint8Array(buf);
	all.set([1, 2, 3, 4, 5, 6, 7, 8]);
	new Uint8Array(buf, 0, 4).copyWithin(2, 0);
	assert(compareArray(all, [1, 2, 1, 2, 5, 6, 7, 8]), "Uint8Array");

	const buf2 = new ArrayBuffer(16);
	const all2 = new Uint8Array(buf2);
	all2.set([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16]);
	new Uint16Array(buf2, 2, 3).copyWithin(1, 0);
	assert(compareArray(all2, [1, 2, 3, 4, 3, 4, 5, 6, 9, 10, 11, 12, 13, 14, 15, 16]), "Uint16Array with offset");

	// count is 0, so a detached buffer must not cause a TypeError
	const ta = new Uint8Array(4);
	assert.sameValue(ta.copyWithin({valueOf() { ta.buffer.transfer(); return 4; }}, 0), ta, "count is 0");
	const ta1 = new Uint8Array(4);
	assert.throws(TypeError, () => {
		ta1.copyWithin(0, {valueOf() { ta1.buffer.transfer(); return 1; }});
	}, "count is greater than 0");
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
