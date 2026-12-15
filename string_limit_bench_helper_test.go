package goja

// setBenchMaxStringLength is kept apart from string_limit_bench_test.go so that the benchmarks can run against a
// version without SetMaxStringLength: bench-compare.sh replaces this file with a no-op there.
func setBenchMaxStringLength(r *Runtime, length int) {
	r.SetMaxStringLength(length)
}
