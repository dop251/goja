package goja

import (
	"fmt"
	"strings"
	"testing"
)

func makeInMemoryResolver(t *testing.T, sources map[string]string) ModuleResolver {
	t.Helper()
	cache := make(map[string]*ModuleProgram)
	return func(referencingModule, specifier string) (*ModuleProgram, error) {
		if mp, ok := cache[specifier]; ok {
			return mp, nil
		}
		src, ok := sources[specifier]
		if !ok {
			return nil, fmt.Errorf("module %q not found (imported from %q)", specifier, referencingModule)
		}
		mp, err := CompileModule(specifier, src)
		if err != nil {
			return nil, err
		}
		cache[specifier] = mp
		return mp, nil
	}
}

func TestES6ModuleLiveBindings(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./counter.js": `
			export let count = 0;
			export function inc() { count++; }
			export default function getCount() { return count; }
		`,
	}))

	ns, err := vm.RunModuleString("main.js", `
		import getCount, { count, inc } from "./counter.js";
		export const before = count;
		inc();
		inc();
		export const after = count;
		export const viaDefault = getCount();
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ns.Get("before").ToInteger(); got != 0 {
		t.Fatalf("expected before=0, got %d", got)
	}
	if got := ns.Get("after").ToInteger(); got != 2 {
		t.Fatalf("expected after=2, got %d", got)
	}
	if got := ns.Get("viaDefault").ToInteger(); got != 2 {
		t.Fatalf("expected viaDefault=2, got %d", got)
	}
}

func TestES6ModuleCyclicDependenciesAndHoisting(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./a.js": `
			import { b } from "./b.js";
			export function a(n) { return n <= 0 ? 0 : b(n - 1) + 1; }
		`,
		"./b.js": `
			import { a } from "./a.js";
			export function b(n) { return n <= 0 ? 0 : a(n - 1) + 1; }
		`,
	}))

	ns, err := vm.RunModuleString("main.js", `
		import { a } from "./a.js";
		export const result = a(10);
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ns.Get("result").ToInteger(); got != 10 {
		t.Fatalf("expected result=10, got %d", got)
	}
}

func TestES6ModuleImmutableImportBinding(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./x.js": `export let x = 1;`,
	}))

	_, err := vm.RunModuleString("main.js", `
		import { x } from "./x.js";
		x = 2;
	`)
	if err == nil {
		t.Fatal("expected TypeError assigning to imported binding")
	}
	if !strings.Contains(err.Error(), "TypeError") {
		t.Fatalf("expected TypeError, got: %v", err)
	}
}

func TestES6ModuleReExportsAndNamespace(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./leaf.js": `
			export const a = 1;
			export const b = 2;
			export default 99;
		`,
		"./mid.js": `
			export * from "./leaf.js";
			export * as leafNS from "./leaf.js";
			export { default as leafDefault } from "./leaf.js";
		`,
	}))

	ns, err := vm.RunModuleString("main.js", `
		import * as mid from "./mid.js";
		export const keys = Object.keys(mid).join(",");
		export const sum = mid.a + mid.b + mid.leafDefault + mid.leafNS.default;
		export const tag = Object.prototype.toString.call(mid);
		export const protoIsNull = Object.getPrototypeOf(mid) === null;
		export const topThis = this;
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ns.Get("keys").String(); got != "a,b,leafDefault,leafNS" {
		t.Fatalf("unexpected keys: %q", got)
	}
	if got := ns.Get("sum").ToInteger(); got != 201 {
		t.Fatalf("expected sum=201, got %d", got)
	}
	if got := ns.Get("tag").String(); got != "[object Module]" {
		t.Fatalf("expected [object Module], got %q", got)
	}
	if !ns.Get("protoIsNull").ToBoolean() {
		t.Fatal("expected Module Namespace prototype to be null")
	}
	if ns.Get("topThis") != Undefined() {
		t.Fatalf("expected top-level this in module to be undefined, got %v", ns.Get("topThis"))
	}
}

func TestES6ModuleReuseAcrossRuntimes(t *testing.T) {
	dep, err := CompileModule("dep.js", `export let n = 0; export function bump() { return ++n; }`)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := CompileModule("entry.js", `import { bump } from "./dep.js"; export const v = bump();`)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		vm := New()
		vm.SetModuleResolver(func(_, spec string) (*ModuleProgram, error) {
			if spec == "./dep.js" {
				return dep, nil
			}
			return nil, fmt.Errorf("not found: %s", spec)
		})
		ns, err := vm.RunModule(entry)
		if err != nil {
			t.Fatalf("runtime %d error: %v", i, err)
		}
		if got := ns.Get("v").ToInteger(); got != 1 {
			t.Fatalf("runtime %d expected isolated v=1, got %d", i, got)
		}
	}
}

func TestES6ModuleDirectEvalAndClosures(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./vals.js": `
			export let v = 10;
			export function setV(x) { v = x; }
		`,
	}))

	ns, err := vm.RunModuleString("main.js", `
		import { v, setV } from "./vals.js";
		const readViaClosure = () => v;
		const readViaEval = () => eval("v");
		export const a = readViaClosure();
		export const b = readViaEval();
		setV(42);
		export const c = readViaClosure();
		export const d = readViaEval();
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for name, want := range map[string]int64{"a": 10, "b": 10, "c": 42, "d": 42} {
		if got := ns.Get(name).ToInteger(); got != want {
			t.Fatalf("%s: expected %d, got %d", name, want, got)
		}
	}
}

func TestES6ModuleForbidsHTMLComments(t *testing.T) {
	if _, err := CompileModule("html.js", "<!-- comment\nexport const x = 1;"); err == nil {
		t.Fatal("expected SyntaxError for HTML open comment in module")
	}
	if _, err := CompileModule("html2.js", "--> comment\nexport const x = 1;"); err == nil {
		t.Fatal("expected SyntaxError for HTML close comment in module")
	}
}

// Resolver errors during namespace creation must return an error rather than panic.
func TestES6ModuleNamespaceResolverErrorNoPanic(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./a.js": `
			import "./b.js";
			export * from "./missing.js";
		`,
		"./b.js": `
			import * as a from "./a.js";
			export const x = a;
		`,
	}))

	_, err := vm.RunModuleString("entry.js", `import "./a.js";`)
	if err == nil {
		t.Fatal("expected error for missing module")
	}
}

// A resolver that recompiles acyclic dependencies on each call must not cause nil env access.
func TestES6ModuleNonCachingResolver(t *testing.T) {
	sources := map[string]string{
		"./dep.js": `export const v = 7;`,
	}
	vm := New()
	vm.SetModuleResolver(func(ref, spec string) (*ModuleProgram, error) {
		src, ok := sources[spec]
		if !ok {
			return nil, fmt.Errorf("not found: %s", spec)
		}
		// Intentionally recompile every time without caching
		return CompileModule(spec, src)
	})

	ns, err := vm.RunModuleString("main.js", `
		import { v } from "./dep.js";
		export const doubled = v * 2;
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ns.Get("doubled").ToInteger(); got != 14 {
		t.Fatalf("expected 14, got %d", got)
	}
}

// A non-caching resolver on a cyclic module graph must fail with a linking depth error instead of exhausting the stack.
func TestES6ModuleNonCachingCyclicResolverDepthLimit(t *testing.T) {
	sources := map[string]string{
		"./a.js": `import "./b.js"; export const a = 1;`,
		"./b.js": `import "./a.js"; export const b = 2;`,
	}
	vm := New()
	vm.SetModuleResolver(func(ref, spec string) (*ModuleProgram, error) {
		src, ok := sources[spec]
		if !ok {
			return nil, fmt.Errorf("not found: %s", spec)
		}
		return CompileModule(spec, src)
	})

	_, err := vm.RunModuleString("entry.js", `import "./a.js";`)
	if err == nil || !strings.Contains(err.Error(), "Maximum module linking depth") {
		t.Fatalf("expected linking depth RangeError, got: %v", err)
	}
}

// An interrupt triggered inside a module's Promise microtask must be returned as *InterruptedError, not panic.
func TestES6ModuleInterruptInMicrotask(t *testing.T) {
	vm := New()
	vm.Set("triggerInterrupt", func(call FunctionCall) Value {
		vm.Interrupt("microtask timeout")
		return Undefined()
	})

	_, err := vm.RunModuleString("main.js", `
		Promise.resolve().then(() => {
			triggerInterrupt();
			for (;;) {}
		});
	`)
	if err == nil {
		t.Fatal("expected InterruptedError")
	}
	if _, ok := err.(*InterruptedError); !ok {
		t.Fatalf("expected *InterruptedError, got %T: %v", err, err)
	}
	// Verify interrupt state was cleaned up by leaveAbrupt()
	vm.ClearInterrupt()
	v, err := vm.RunString("1 + 1")
	if err != nil || v.ToInteger() != 2 {
		t.Fatalf("runtime unusable after microtask interrupt: v=%v err=%v", v, err)
	}
}

// A panic inside the host resolver must not leave the module wedged in linking state.
func TestES6ModuleResolverPanicRecovery(t *testing.T) {
	vm := New()
	shouldPanic := true
	dep, err := CompileModule("dep.js", `export const ok = 123;`)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := CompileModule("entry.js", `import { ok } from "./dep.js"; export const res = ok;`)
	if err != nil {
		t.Fatal(err)
	}

	vm.SetModuleResolver(func(ref, spec string) (*ModuleProgram, error) {
		if shouldPanic {
			panic("boom from host resolver")
		}
		return dep, nil
	})

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic from resolver")
			}
		}()
		_, _ = vm.RunModule(entry)
	}()

	shouldPanic = false
	ns, err := vm.RunModule(entry)
	if err != nil {
		t.Fatalf("expected retry after panic to succeed, got: %v", err)
	}
	if got := ns.Get("res").ToInteger(); got != 123 {
		t.Fatalf("expected 123, got %d", got)
	}
}

// Promise microtasks queued by dependencies must run after the importing module's synchronous body.
func TestES6ModuleMicrotaskOrdering(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./dep.js": `
			export const log = [];
			log.push("dep-sync");
			Promise.resolve().then(() => log.push("dep-microtask"));
		`,
	}))

	ns, err := vm.RunModuleString("main.js", `
		import { log } from "./dep.js";
		log.push("main-sync");
		Promise.resolve().then(() => log.push("main-microtask"));
		export { log };
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := fmt.Sprintf("%v", ns.Get("log").Export())
	want := "[dep-sync main-sync dep-microtask main-microtask]"
	if got != want {
		t.Fatalf("unexpected microtask order: got %s, want %s", got, want)
	}
}

// Setting a property on Object.create(ns) must throw TypeError in strict mode.
func TestES6ModuleNamespacePrototypeSetThrows(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./m.js": `export const foo = 1;`,
	}))

	_, err := vm.RunModuleString("main.js", `
		import * as ns from "./m.js";
		const o = Object.create(ns);
		o.foo = 2;
	`)
	if err == nil || !strings.Contains(err.Error(), "TypeError") {
		t.Fatalf("expected TypeError when setting property via namespace prototype, got: %v", err)
	}
}

// 'await' is a reserved identifier anywhere inside a module (including inside nested regular functions).
func TestES6ModuleForbidsAwaitIdentifierInNestedFunctions(t *testing.T) {
	cases := []string{
		`function f() { var await; }`,
		`function f(await) {}`,
		`function f() { return await; }`,
		`const f = () => { let await = 1; };`,
		`function f() { var aw\u0061it; }`,
	}
	for _, src := range cases {
		if _, err := CompileModule("mod.js", src); err == nil {
			t.Fatalf("expected SyntaxError for %q in module", src)
		}
	}
	// Async functions using await expression and property names named 'await' must still work.
	valid := []string{
		`export async function f(p) { return await p; }`,
		`export const o = { await: 1 }; export const x = o.await;`,
	}
	for _, src := range valid {
		if _, err := CompileModule("mod.js", src); err != nil {
			t.Fatalf("unexpected error for %q: %v", src, err)
		}
	}
}

// Diamond export-* graphs must resolve in linear time without exponential blowup.
func TestES6ModuleDiamondExportStarLinearTime(t *testing.T) {
	const depth = 25
	sources := make(map[string]string)
	sources[fmt.Sprintf("./n%d.js", depth)] = `export const leaf = 42;`
	for i := 0; i < depth; i++ {
		next := fmt.Sprintf("./n%d.js", i+1)
		// Two branches referencing the same downstream graph via export *
		a := fmt.Sprintf("./a%d.js", i)
		b := fmt.Sprintf("./b%d.js", i)
		sources[a] = fmt.Sprintf(`export * from %q;`, next)
		sources[b] = fmt.Sprintf(`export * from %q;`, next)
		sources[fmt.Sprintf("./n%d.js", i)] = fmt.Sprintf("export * from %q;\nexport * from %q;\n", a, b)
	}
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, sources))

	ns, err := vm.RunModuleString("main.js", `
		import { leaf } from "./n0.js";
		export { leaf };
	`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ns.Get("leaf").ToInteger(); got != 42 {
		t.Fatalf("expected 42, got %d", got)
	}
}

// Uncatchable InterruptedError must not permanently poison a module's evalError.
func TestES6ModuleInterruptDoesNotPoisonModule(t *testing.T) {
	vm := New()
	shouldInterrupt := true
	vm.Set("maybeInterrupt", func(call FunctionCall) Value {
		if shouldInterrupt {
			vm.Interrupt("timeout")
		}
		return vm.ToValue(99)
	})

	mp, err := CompileModule("m.js", `export const val = maybeInterrupt();`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = vm.RunModule(mp)
	if err == nil {
		t.Fatal("expected InterruptedError")
	}
	if _, ok := err.(*InterruptedError); !ok {
		t.Fatalf("expected *InterruptedError, got %T: %v", err, err)
	}

	vm.ClearInterrupt()
	shouldInterrupt = false
	ns, err := vm.RunModule(mp)
	if err != nil {
		t.Fatalf("expected module retry after interrupt to succeed, got: %v", err)
	}
	if got := ns.Get("val").ToInteger(); got != 99 {
		t.Fatalf("expected 99, got %d", got)
	}
}

// Repeated RunModuleString calls must not retain ephemeral entry modules in Runtime.
func TestES6ModuleRunModuleStringNoLeak(t *testing.T) {
	vm := New()
	for i := 0; i < 20; i++ {
		if _, err := vm.RunModuleString("tmp.js", `export const x = 1;`); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(vm.moduleInstances); n != 0 {
		t.Fatalf("expected 0 retained module instances after RunModuleString, got %d", n)
	}
}

// Module Namespace Export() must return the exported key-value map.
func TestES6ModuleNamespaceExport(t *testing.T) {
	vm := New()
	ns, err := vm.RunModuleString("m.js", `
		export const a = 1;
		export const b = "hello";
		export default true;
	`)
	if err != nil {
		t.Fatal(err)
	}
	exported, ok := ns.Export().(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", ns.Export())
	}
	if exported["a"] != int64(1) || exported["b"] != "hello" || exported["default"] != true {
		t.Fatalf("unexpected exported map: %#v", exported)
	}
}

// Syntax errors in imported dependencies must be wrapped consistently as *Exception.
func TestES6ModuleDependencySyntaxErrorWrapped(t *testing.T) {
	vm := New()
	vm.SetModuleResolver(makeInMemoryResolver(t, map[string]string{
		"./bad.js": `export const = 1;`,
	}))

	_, err := vm.RunModuleString("main.js", `import "./bad.js";`)
	if err == nil {
		t.Fatal("expected error")
	}
	if _, ok := err.(*Exception); !ok {
		t.Fatalf("expected *Exception for dependency syntax error, got %T: %v", err, err)
	}
}

// CompileAST and CompileModuleAST must reject ASTs parsed with the mismatched goal.
func TestES6ModuleASTGoalMismatch(t *testing.T) {
	modAST, err := ParseModule("m.js", `export const x = 1;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileAST(modAST, true); err == nil {
		t.Fatal("expected CompileAST to reject module AST")
	}

	scriptAST, err := Parse("s.js", `const x = 1;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileModuleAST(scriptAST); err == nil {
		t.Fatal("expected CompileModuleAST to reject script AST")
	}
}
