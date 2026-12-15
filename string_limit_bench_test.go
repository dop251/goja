package goja

import "testing"

// These benchmarks cover the paths that check the limit set by SetMaxStringLength. Each runs twice: with no limit
// set (the default), and with a limit high enough never to trigger. The limit is set through
// setBenchMaxStringLength, in string_limit_bench_helper_test.go, so that this file also compiles against a version
// without SetMaxStringLength, for a before-and-after comparison.

const benchStringLimit = 1 << 30

func benchmarkStringScript(b *testing.B, setup, script string) {
	prog := MustCompile("bench.js", script, false)
	for _, variant := range []struct {
		name  string
		limit bool
	}{{"NoLimit", false}, {"Limit", true}} {
		b.Run(variant.name, func(b *testing.B) {
			vm := New()
			if variant.limit {
				setBenchMaxStringLength(vm, benchStringLimit)
			}
			if setup != "" {
				if _, err := vm.RunString(setup); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := vm.RunProgram(prog); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkStringPlusSmall(b *testing.B) {
	benchmarkStringScript(b, `var a = 'abc', c = 'def';`, `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += (a + c).length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringPlusMedium(b *testing.B) {
	benchmarkStringScript(b, `var a = 'abcdefgh'.repeat(128), c = 'ijklmnop'.repeat(128);`, `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += (a + c).length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringPlusAssign(b *testing.B) {
	benchmarkStringScript(b, "", `
	(function() {
		var s = '';
		for (var i = 0; i < 1000; i++) {
			s += 'item ' + i + ', ';
		}
		return s.length;
	})();
	`)
}

func BenchmarkStringTemplate(b *testing.B) {
	benchmarkStringScript(b, `var user = 'alice', host = 'example.com';`, "\n"+
		"(function() {\n"+
		"	var n = 0;\n"+
		"	for (var i = 0; i < 1000; i++) {\n"+
		"		n += `${user}@${host}/${i}`.length;\n"+
		"	}\n"+
		"	return n;\n"+
		"})();\n")
}

func BenchmarkStringConcatMethod(b *testing.B) {
	benchmarkStringScript(b, `var a = 'abc', c = 'def', d = 'ghi';`, `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += a.concat(c, d).length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringRepeat(b *testing.B) {
	benchmarkStringScript(b, "", `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += 'ab'.repeat(32).length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringPadStart(b *testing.B) {
	benchmarkStringScript(b, "", `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += String(i).padStart(8, '0').length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringPadEnd(b *testing.B) {
	benchmarkStringScript(b, "", `
	(function() {
		var n = 0;
		for (var i = 0; i < 1000; i++) {
			n += String(i).padEnd(8, '.').length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringJoin10(b *testing.B) {
	benchmarkStringScript(b, `var arr = []; for (var i = 0; i < 10; i++) arr.push('item' + i);`, `
	(function() {
		var n = 0;
		for (var i = 0; i < 100; i++) {
			n += arr.join(', ').length;
		}
		return n;
	})();
	`)
}

func BenchmarkStringJoin1000(b *testing.B) {
	benchmarkStringScript(b, `var arr = []; for (var i = 0; i < 1000; i++) arr.push('item' + i);`, `
	arr.join(', ').length;
	`)
}
