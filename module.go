package goja

import (
	"fmt"
	"sort"

	js_ast "github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
	"github.com/dop251/goja/token"
	"github.com/dop251/goja/unistring"
)

type _moduleHalt struct{}

var moduleHalt _moduleHalt

func (_moduleHalt) exec(vm *vm) {
	vm.pc = -1
}

// ModuleResolver resolves an import specifier relative to referencingModule
// and returns the compiled ModuleProgram.
// To preserve ECMAScript module identity and prevent unbounded recursion on
// cyclic module graphs, implementations must return the same *ModuleProgram
// pointer for identical resolved modules.
type ModuleResolver func(referencingModule, specifier string) (*ModuleProgram, error)

const maxModuleLinkDepth = 1024

type importEntry struct {
	moduleRequest string
	importName    unistring.String // "*" for namespace import, "default" for default, or export name
	localName     unistring.String
	isNamespace   bool
	offset        int
}

type exportEntry struct {
	exportName    unistring.String // empty for `export * from "mod"`
	moduleRequest string           // empty for local exports
	importName    unistring.String // "*" for `export * from` or `export * as ns from`, or imported export name
	localName     unistring.String // empty for indirect/star exports
	isStar        bool
	isNamespace   bool
	offset        int
}

// ModuleProgram is a compiled, runtime-independent representation of an ECMAScript Module.
// It can be run across one or more Runtime instances via Runtime.RunModule.
type ModuleProgram struct {
	name string
	prg  *Program

	bodyStartPC int

	requestedModules      []string
	importEntries         []importEntry
	localExportEntries    []exportEntry
	indirectExportEntries []exportEntry
	starExportEntries     []exportEntry

	envSize      int
	envNames     map[unistring.String]uint32
	thisSlot     uint32
	varSlots     []uint32
	localIsVar   map[unistring.String]bool
	localSlotMap map[unistring.String]uint32
}

// Name returns the module's name/path.
func (m *ModuleProgram) Name() string {
	return m.name
}

// RequestedModules returns the module specifiers imported or re-exported by this
// module in source order (per ECMA-262 [[RequestedModules]], preserving duplicates).
func (m *ModuleProgram) RequestedModules() []string {
	out := make([]string, len(m.requestedModules))
	copy(out, m.requestedModules)
	return out
}

// ParseModule parses JavaScript source code with the ECMAScript Module goal.
func ParseModule(name, src string, options ...parser.Option) (*js_ast.Program, error) {
	opts := make([]parser.Option, 0, len(options)+1)
	opts = append(opts, options...)
	opts = append(opts, parser.WithModule)
	return Parse(name, src, opts...)
}

// CompileModule parses and compiles JavaScript source code as an ECMAScript Module.
func CompileModule(name, src string, options ...parser.Option) (*ModuleProgram, error) {
	astPrg, err := ParseModule(name, src, options...)
	if err != nil {
		return nil, err
	}
	return CompileModuleAST(astPrg)
}

// CompileModuleAST compiles a parsed module AST (produced by ParseModule) into a ModuleProgram.
func CompileModuleAST(prg *js_ast.Program) (mp *ModuleProgram, err error) {
	if !prg.IsModule {
		return nil, &CompilerSyntaxError{
			CompilerError: CompilerError{
				File:    prg.File,
				Message: "Cannot compile a script AST as a module; use ParseModule",
			},
		}
	}
	c := newCompiler()

	defer func() {
		if x := recover(); x != nil {
			mp = nil
			switch x1 := x.(type) {
			case *CompilerSyntaxError:
				err = x1
			default:
				panic(x)
			}
		}
	}()

	mp = c.compileModule(prg)
	return
}

func (c *compiler) compileModule(in *js_ast.Program) *ModuleProgram {
	c.p.src = in.File

	// Outer global scope (strict) so unresolved names resolve to global env
	c.newScope()
	globalScope := c.scope
	globalScope.dynamic = true
	globalScope.strict = true

	// Module Environment Record scope
	c.newBlockScope()
	modScope := c.scope
	modScope.strict = true
	modScope.variable = true
	modScope.needStash = true

	mp := &ModuleProgram{
		prg:          c.p,
		localIsVar:   make(map[unistring.String]bool),
		localSlotMap: make(map[unistring.String]uint32),
	}
	if in.File != nil {
		mp.name = in.File.Name()
	}

	addRequest := func(spec string) {
		mp.requestedModules = append(mp.requestedModules, spec)
	}

	// First pass: collect imports, exports, lexical declarations, hoisted functions, var declarations,
	// and validate all ES6 Module early errors (ECMA-262 15.2.1.1, 15.2.2.1, 15.2.3.1).
	lexNames := make(map[unistring.String]int)
	exportedNames := make(map[unistring.String]struct{})
	importByLocal := make(map[unistring.String]importEntry)

	addExportName := func(name unistring.String, offset int) {
		if _, exists := exportedNames[name]; exists {
			c.throwSyntaxErrorf(offset, "Duplicate export of '%s'", name)
		}
		exportedNames[name] = struct{}{}
	}

	addLexName := func(name unistring.String, offset int, allowLet bool) {
		if !allowLet && name == "let" {
			c.throwSyntaxError(offset, "let is disallowed as a lexically bound name")
		}
		c.checkIdentifierName(name, offset)
		c.checkIdentifierLName(name, offset)
		if _, exists := lexNames[name]; exists {
			c.throwSyntaxErrorf(offset, "Identifier '%s' has already been declared", name)
		}
		lexNames[name] = offset
	}

	// Create 'this' binding in module scope (evaluates to undefined)
	thisBinding := modScope.createThisBinding()
	thisBinding.inStash = true

	type hoistedFunc struct {
		fn      *js_ast.FunctionLiteral
		binding *binding
		lhsName unistring.String
	}
	var hoistedFuncs []hoistedFunc
	var defaultBinding *binding
	var rawLocalExports []exportEntry

	// Collect top-level var names in deterministic source order
	varNames := make(map[unistring.String]int)
	var varOrder []unistring.String
	for _, vd := range in.DeclarationList {
		for _, item := range vd.List {
			c.createBindings(item.Target, func(name unistring.String, offset int) {
				c.checkIdentifierName(name, offset)
				c.checkIdentifierLName(name, offset)
				if _, exists := varNames[name]; !exists {
					varNames[name] = offset
					varOrder = append(varOrder, name)
				}
			})
		}
	}

	// Process module items
	for _, st := range in.Body {
		switch st := st.(type) {
		case *js_ast.ImportDeclaration:
			req := st.From.Value.String()
			addRequest(req)
			if st.DefaultBinding != nil {
				name := st.DefaultBinding.Name
				offset := int(st.DefaultBinding.Idx) - 1
				addLexName(name, offset, true)
				ie := importEntry{
					moduleRequest: req,
					importName:    "default",
					localName:     name,
					offset:        offset,
				}
				mp.importEntries = append(mp.importEntries, ie)
				importByLocal[name] = ie
				b, _ := modScope.bindNameLexical(name, true, offset)
				b.isImport = true
				b.isConst = true
				b.isStrict = true
				b.inStash = true
			}
			if st.NamespaceBinding != nil {
				name := st.NamespaceBinding.Name
				offset := int(st.NamespaceBinding.Idx) - 1
				addLexName(name, offset, true)
				ie := importEntry{
					moduleRequest: req,
					importName:    "*",
					localName:     name,
					isNamespace:   true,
					offset:        offset,
				}
				mp.importEntries = append(mp.importEntries, ie)
				importByLocal[name] = ie
				b, _ := modScope.bindNameLexical(name, true, offset)
				b.isConst = true
				b.isStrict = true
				b.inStash = true
			}
			for _, spec := range st.NamedImports {
				name := spec.Local.Name
				offset := int(spec.Local.Idx) - 1
				addLexName(name, offset, true)
				ie := importEntry{
					moduleRequest: req,
					importName:    spec.Imported,
					localName:     name,
					offset:        offset,
				}
				mp.importEntries = append(mp.importEntries, ie)
				importByLocal[name] = ie
				b, _ := modScope.bindNameLexical(name, true, offset)
				b.isImport = true
				b.isConst = true
				b.isStrict = true
				b.inStash = true
			}

		case *js_ast.ExportDeclaration:
			if st.From != nil {
				req := st.From.Value.String()
				addRequest(req)
				if st.All {
					if st.HasNamespace {
						offset := int(st.NamespaceIdx) - 1
						addExportName(st.Namespace, offset)
						mp.indirectExportEntries = append(mp.indirectExportEntries, exportEntry{
							exportName:    st.Namespace,
							moduleRequest: req,
							importName:    "*",
							isNamespace:   true,
							offset:        offset,
						})
					} else {
						mp.starExportEntries = append(mp.starExportEntries, exportEntry{
							moduleRequest: req,
							importName:    "*",
							isStar:        true,
							offset:        int(st.Export) - 1,
						})
					}
				} else {
					for _, spec := range st.NamedExports {
						offset := int(spec.ExportedIdx) - 1
						addExportName(spec.Exported, offset)
						mp.indirectExportEntries = append(mp.indirectExportEntries, exportEntry{
							exportName:    spec.Exported,
							moduleRequest: req,
							importName:    spec.Local,
							offset:        int(spec.LocalIdx) - 1,
						})
					}
				}
			} else if st.Default {
				offset := int(st.Export) - 1
				addExportName("default", offset)
				if st.Declaration != nil {
					switch decl := st.Declaration.(type) {
					case *js_ast.FunctionDeclaration:
						if decl.Function.Name != nil {
							name := decl.Function.Name.Name
							fnOffset := int(decl.Function.Name.Idx) - 1
							addLexName(name, fnOffset, true)
							b, _ := modScope.bindNameLexical(name, true, fnOffset)
							b.inStash = true
							hoistedFuncs = append(hoistedFuncs, hoistedFunc{fn: decl.Function, binding: b})
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: "default",
								localName:  name,
								offset:     fnOffset,
							})
						} else {
							b, _ := modScope.bindNameLexical(defaultExportBindingName, true, offset)
							b.inStash = true
							defaultBinding = b
							hoistedFuncs = append(hoistedFuncs, hoistedFunc{fn: decl.Function, binding: b, lhsName: "default"})
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: "default",
								localName:  defaultExportBindingName,
								offset:     offset,
							})
						}
					case *js_ast.ClassDeclaration:
						if decl.Class.Name != nil {
							name := decl.Class.Name.Name
							clsOffset := int(decl.Class.Name.Idx) - 1
							addLexName(name, clsOffset, true)
							b, _ := modScope.bindNameLexical(name, true, clsOffset)
							b.inStash = true
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: "default",
								localName:  name,
								offset:     clsOffset,
							})
						} else {
							b, _ := modScope.bindNameLexical(defaultExportBindingName, true, offset)
							b.inStash = true
							defaultBinding = b
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: "default",
								localName:  defaultExportBindingName,
								offset:     offset,
							})
						}
					}
				} else {
					b, _ := modScope.bindNameLexical(defaultExportBindingName, true, offset)
					b.isConst = true
					b.isStrict = true
					b.inStash = true
					defaultBinding = b
					rawLocalExports = append(rawLocalExports, exportEntry{
						exportName: "default",
						localName:  defaultExportBindingName,
						offset:     offset,
					})
				}
			} else if st.Declaration != nil {
				switch decl := st.Declaration.(type) {
				case *js_ast.VariableStatement:
					for _, item := range decl.List {
						c.createBindings(item.Target, func(name unistring.String, offset int) {
							addExportName(name, offset)
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: name,
								localName:  name,
								offset:     offset,
							})
						})
					}
				case *js_ast.LexicalDeclaration:
					isConst := decl.Token == token.CONST
					for _, item := range decl.List {
						c.createBindings(item.Target, func(name unistring.String, offset int) {
							addLexName(name, offset, false)
							addExportName(name, offset)
							b, _ := modScope.bindNameLexical(name, true, offset)
							if isConst {
								b.isConst = true
								b.isStrict = true
							}
							b.inStash = true
							rawLocalExports = append(rawLocalExports, exportEntry{
								exportName: name,
								localName:  name,
								offset:     offset,
							})
						})
					}
				case *js_ast.FunctionDeclaration:
					name := decl.Function.Name.Name
					offset := int(decl.Function.Name.Idx) - 1
					addLexName(name, offset, true)
					addExportName(name, offset)
					b, _ := modScope.bindNameLexical(name, true, offset)
					b.inStash = true
					hoistedFuncs = append(hoistedFuncs, hoistedFunc{fn: decl.Function, binding: b})
					rawLocalExports = append(rawLocalExports, exportEntry{
						exportName: name,
						localName:  name,
						offset:     offset,
					})
				case *js_ast.ClassDeclaration:
					name := decl.Class.Name.Name
					offset := int(decl.Class.Name.Idx) - 1
					addLexName(name, offset, true)
					addExportName(name, offset)
					b, _ := modScope.bindNameLexical(name, true, offset)
					b.inStash = true
					rawLocalExports = append(rawLocalExports, exportEntry{
						exportName: name,
						localName:  name,
						offset:     offset,
					})
				}
			} else {
				// export { a, b as c };
				for _, spec := range st.NamedExports {
					offset := int(spec.LocalIdx) - 1
					c.checkIdentifierName(spec.Local, offset)
					addExportName(spec.Exported, int(spec.ExportedIdx)-1)
					rawLocalExports = append(rawLocalExports, exportEntry{
						exportName: spec.Exported,
						localName:  spec.Local,
						offset:     offset,
					})
				}
			}

		case *js_ast.FunctionDeclaration:
			name := st.Function.Name.Name
			offset := int(st.Function.Name.Idx) - 1
			addLexName(name, offset, true)
			b, _ := modScope.bindNameLexical(name, true, offset)
			b.inStash = true
			hoistedFuncs = append(hoistedFuncs, hoistedFunc{fn: st.Function, binding: b})

		case *js_ast.LexicalDeclaration:
			isConst := st.Token == token.CONST
			for _, item := range st.List {
				c.createBindings(item.Target, func(name unistring.String, offset int) {
					addLexName(name, offset, false)
					b, _ := modScope.bindNameLexical(name, true, offset)
					if isConst {
						b.isConst = true
						b.isStrict = true
					}
					b.inStash = true
				})
			}

		case *js_ast.ClassDeclaration:
			name := st.Class.Name.Name
			offset := int(st.Class.Name.Idx) - 1
			addLexName(name, offset, true)
			b, _ := modScope.bindNameLexical(name, true, offset)
			b.inStash = true
		}
	}

	// Check var / lexical name collisions and bind all vars in deterministic order
	for _, name := range varOrder {
		offset := varNames[name]
		if _, exists := lexNames[name]; exists {
			c.throwSyntaxErrorf(offset, "Identifier '%s' has already been declared", name)
		}
		b, _ := modScope.bindName(name)
		b.inStash = true
	}

	// Verify every local export refers to a bound name in this module,
	// and classify re-exports of imported bindings into indirectExportEntries (ECMA-262 16.2.1.7.1).
	for _, ee := range rawLocalExports {
		if ee.localName != defaultExportBindingName {
			if _, isLex := lexNames[ee.localName]; !isLex {
				if _, isVar := varNames[ee.localName]; !isVar {
					c.throwSyntaxErrorf(ee.offset, "Export '%s' is not defined in module", ee.localName)
				}
			}
		}
		if ie, isImp := importByLocal[ee.localName]; isImp {
			mp.indirectExportEntries = append(mp.indirectExportEntries, exportEntry{
				exportName:    ee.exportName,
				moduleRequest: ie.moduleRequest,
				importName:    ie.importName,
				isNamespace:   ie.isNamespace,
				offset:        ee.offset,
			})
		} else {
			mp.localExportEntries = append(mp.localExportEntries, ee)
		}
	}

	// Phase 1 bytecode (PC 0..bodyStartPC-1): create and bind all hoisted function declarations
	for _, hf := range hoistedFuncs {
		fl := c.compileFunctionLiteral(hf.fn, false)
		if hf.lhsName != "" {
			fl.lhsName = hf.lhsName
		}
		fl.emitGetter(true)
		hf.binding.emitInitP()
	}
	c.emit(moduleHalt)
	mp.bodyStartPC = len(c.p.code)

	// Phase 2 bytecode (PC bodyStartPC..): execute module body statements
	for _, st := range in.Body {
		switch st := st.(type) {
		case *js_ast.ImportDeclaration:
			// Already linked in InitializeEnvironment
		case *js_ast.FunctionDeclaration:
			// Already hoisted in Phase 1
		case *js_ast.ExportDeclaration:
			if st.From != nil || st.All || len(st.NamedExports) > 0 {
				continue
			}
			if st.Declaration != nil {
				switch decl := st.Declaration.(type) {
				case *js_ast.FunctionDeclaration:
					// Already hoisted in Phase 1
				case *js_ast.VariableStatement:
					c.compileVariableStatement(decl)
				case *js_ast.LexicalDeclaration:
					c.compileLexicalDeclaration(decl)
				case *js_ast.ClassDeclaration:
					if decl.Class.Name != nil {
						c.compileClassDeclaration(decl)
					} else {
						cl := c.compileClassLiteral(decl.Class, false)
						cl.lhsName = "default"
						cl.emitGetter(true)
						defaultBinding.emitInitP()
					}
				}
			} else if st.Default && st.Expression != nil {
				c.emitNamedOrConst(c.compileExpression(st.Expression), "default")
				defaultBinding.emitInitP()
			}
		default:
			c.compileStatement(st, false)
		}
	}

	// Ensure every binding in modScope is placed in stash
	for _, b := range modScope.bindings {
		b.inStash = true
	}

	stashSize, _ := modScope.finaliseVarAlloc(0)
	mp.envSize = stashSize
	mp.envNames = modScope.makeNamesMap()

	for i, b := range modScope.bindings {
		slot := uint32(i)
		if b.name == thisBindingName {
			mp.thisSlot = slot
		}
		if b.isVar {
			mp.varSlots = append(mp.varSlots, slot)
			mp.localIsVar[b.name] = true
		}
		mp.localSlotMap[b.name] = slot
	}

	c.stringCache = nil
	return mp
}

type moduleStatus uint8

const (
	moduleUnlinked moduleStatus = iota
	moduleLinking
	moduleLinked
	moduleEvaluating
	moduleEvaluated
)

type resolvedExport struct {
	module      *moduleInstance
	bindingName unistring.String // "*namespace*" for `export * as ns from "m"`
}

var ambiguousExport = &resolvedExport{}

type moduleInstance struct {
	r   *Runtime
	prg *ModuleProgram

	status           moduleStatus
	dfsIndex         int
	dfsAncestorIndex int
	evalError        error

	resolvedDeps map[string]*moduleInstance
	env          *stash
	namespace    *Object
}

// SetModuleResolver configures the host callback used to resolve imported module specifiers.
func (r *Runtime) SetModuleResolver(resolver ModuleResolver) {
	r.moduleResolver = resolver
}

// DeleteModule removes a compiled ModuleProgram's instance state from this Runtime,
// allowing long-lived runtimes to reclaim memory for modules that are no longer needed.
func (r *Runtime) DeleteModule(mp *ModuleProgram) {
	if r.moduleInstances != nil {
		delete(r.moduleInstances, mp)
	}
}

// RunModuleString parses, compiles, links, and evaluates an ECMAScript module,
// returning its Module Namespace exotic object.
// The ephemeral entry ModuleProgram is not retained in the Runtime after execution.
func (r *Runtime) RunModuleString(name, src string) (*Object, error) {
	mp, err := CompileModule(name, src, r.parserOptions...)
	if err != nil {
		return nil, r.wrapCompilerError(err)
	}
	defer r.DeleteModule(mp)
	return r.RunModule(mp)
}

// RunModule links and evaluates a compiled ModuleProgram in this Runtime,
// returning its Module Namespace exotic object.
func (r *Runtime) RunModule(mp *ModuleProgram) (ns *Object, err error) {
	inst := r.getModuleInstance(mp)
	if err = r.linkModule(inst); err != nil {
		return nil, err
	}
	err = r.evaluateModule(inst)
	if len(r.vm.callStack) == 0 && !isUncatchableException(err) {
		if leaveErr := r.leaveSafe(); leaveErr != nil {
			if err == nil || isUncatchableException(leaveErr) {
				err = leaveErr
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return r.getModuleNamespace(inst)
}

func (r *Runtime) leaveSafe() (err error) {
	defer func() {
		if x := recover(); x != nil {
			if ex := asUncatchableException(x); ex != nil {
				err = ex
				r.leaveAbrupt()
			} else {
				panic(x)
			}
		}
	}()
	r.leave()
	return nil
}

// GetModuleNamespace returns the Module Namespace exotic object for a module,
// linking the module first if it has not yet been linked.
func (r *Runtime) GetModuleNamespace(mp *ModuleProgram) (*Object, error) {
	inst := r.getModuleInstance(mp)
	if inst.status == moduleUnlinked {
		if err := r.linkModule(inst); err != nil {
			return nil, err
		}
	}
	return r.getModuleNamespace(inst)
}

func (r *Runtime) getModuleInstance(mp *ModuleProgram) *moduleInstance {
	if r.moduleInstances == nil {
		r.moduleInstances = make(map[*ModuleProgram]*moduleInstance)
	}
	if inst, ok := r.moduleInstances[mp]; ok {
		return inst
	}
	inst := &moduleInstance{
		r:      r,
		prg:    mp,
		status: moduleUnlinked,
	}
	r.moduleInstances[mp] = inst
	return inst
}

func (r *Runtime) resolveImportedModule(referrer *moduleInstance, specifier string) (*moduleInstance, error) {
	if referrer.resolvedDeps != nil {
		if cached, ok := referrer.resolvedDeps[specifier]; ok {
			return cached, nil
		}
	}
	if r.moduleResolver == nil {
		return nil, &Exception{val: r.newSyntaxError(fmt.Sprintf("No module resolver configured to resolve '%s'", specifier))}
	}
	mp, err := r.moduleResolver(referrer.prg.name, specifier)
	if err != nil {
		return nil, r.wrapCompilerError(err)
	}
	if mp == nil {
		return nil, &Exception{val: r.newSyntaxError(fmt.Sprintf("Module '%s' not found", specifier))}
	}
	inst := r.getModuleInstance(mp)
	if referrer.resolvedDeps == nil {
		referrer.resolvedDeps = make(map[string]*moduleInstance)
	}
	referrer.resolvedDeps[specifier] = inst
	return inst, nil
}

// linkModule implements ECMA-262 15.2.1.16.4 Link() / Instantiate()
func (r *Runtime) linkModule(m *moduleInstance) error {
	if m.status == moduleLinked || m.status == moduleEvaluating || m.status == moduleEvaluated {
		return nil
	}
	var stack []*moduleInstance
	succeeded := false
	defer func() {
		if !succeeded {
			for _, mod := range stack {
				if mod.status == moduleLinking {
					mod.status = moduleUnlinked
					mod.env = nil
					mod.resolvedDeps = nil
					mod.namespace = nil
				}
			}
			if m.status == moduleLinking {
				m.status = moduleUnlinked
				m.env = nil
				m.resolvedDeps = nil
				m.namespace = nil
			}
		}
	}()
	if _, err := r.innerModuleLinking(m, &stack, 0); err != nil {
		return err
	}
	succeeded = true
	return nil
}

func (r *Runtime) innerModuleLinking(m *moduleInstance, stack *[]*moduleInstance, index int) (int, error) {
	if m.status == moduleLinking || m.status == moduleLinked || m.status == moduleEvaluating || m.status == moduleEvaluated {
		return index, nil
	}
	if len(*stack) >= maxModuleLinkDepth {
		return index, &Exception{val: r.newErrorf(r.getRangeError(), "Maximum module linking depth (%d) exceeded (ensure ModuleResolver caches cyclic modules)", maxModuleLinkDepth)}
	}
	m.status = moduleLinking
	m.dfsIndex = index
	m.dfsAncestorIndex = index
	index++
	*stack = append(*stack, m)

	for _, req := range m.prg.requestedModules {
		required, err := r.resolveImportedModule(m, req)
		if err != nil {
			return index, err
		}
		index, err = r.innerModuleLinking(required, stack, index)
		if err != nil {
			return index, err
		}
		if required.status == moduleLinking {
			if required.dfsAncestorIndex < m.dfsAncestorIndex {
				m.dfsAncestorIndex = required.dfsAncestorIndex
			}
		}
	}

	if err := r.initializeModuleEnvironment(m); err != nil {
		return index, err
	}

	if m.dfsAncestorIndex == m.dfsIndex {
		for {
			n := len(*stack) - 1
			required := (*stack)[n]
			*stack = (*stack)[:n]
			required.status = moduleLinked
			if required == m {
				break
			}
		}
	}

	return index, nil
}

func (r *Runtime) initializeModuleEnvironment(m *moduleInstance) error {
	// Step 1: Verify all indirectExportEntries resolve unambiguously
	for _, ee := range m.prg.indirectExportEntries {
		res, err := m.resolveExport(ee.exportName, nil)
		if err != nil {
			return err
		}
		if res == nil {
			return r.wrapCompilerError(&CompilerSyntaxError{
				CompilerError: CompilerError{
					File:    m.prg.prg.src,
					Offset:  ee.offset,
					Message: fmt.Sprintf("The requested module '%s' does not provide an export named '%s'", ee.moduleRequest, ee.importName),
				},
			})
		}
		if res == ambiguousExport {
			return r.wrapCompilerError(&CompilerSyntaxError{
				CompilerError: CompilerError{
					File:    m.prg.prg.src,
					Offset:  ee.offset,
					Message: fmt.Sprintf("Ambiguous export '%s' from module '%s'", ee.importName, ee.moduleRequest),
				},
			})
		}
	}

	// Step 2: Create (or reuse pre-allocated cyclic) Module Environment Record (stash)
	env := r.prepareModuleEnv(m)

	// Step 3: Bind imports
	for _, ie := range m.prg.importEntries {
		importedMod, err := r.resolveImportedModule(m, ie.moduleRequest)
		if err != nil {
			return err
		}
		localSlot := m.prg.localSlotMap[ie.localName]
		if ie.isNamespace {
			ns, err := r.getModuleNamespace(importedMod)
			if err != nil {
				return err
			}
			env.values[localSlot] = ns
		} else {
			res, err := importedMod.resolveExport(ie.importName, nil)
			if err != nil {
				return err
			}
			if res == nil {
				return r.wrapCompilerError(&CompilerSyntaxError{
					CompilerError: CompilerError{
						File:    m.prg.prg.src,
						Offset:  ie.offset,
						Message: fmt.Sprintf("The requested module '%s' does not provide an export named '%s'", ie.moduleRequest, ie.importName),
					},
				})
			}
			if res == ambiguousExport {
				return r.wrapCompilerError(&CompilerSyntaxError{
					CompilerError: CompilerError{
						File:    m.prg.prg.src,
						Offset:  ie.offset,
						Message: fmt.Sprintf("Ambiguous export '%s' from module '%s'", ie.importName, ie.moduleRequest),
					},
				})
			}
			if env.indirect == nil {
				env.indirect = make([]*indirectBinding, len(env.values))
			}
			if res.bindingName == "*namespace*" {
				// `import { ns } from "reexporter"` where reexporter did `export * as ns from "target"`
				ns, err := r.getModuleNamespace(res.module)
				if err != nil {
					return err
				}
				nsStash := &stash{values: []Value{ns}}
				env.indirect[localSlot] = &indirectBinding{stash: nsStash, idx: 0}
			} else {
				// Ensure target module's env exists (in cyclic linking, target may still be on stack)
				res.module.ensureEnvAllocated()
				targetSlot := res.module.prg.localSlotMap[res.bindingName]
				env.indirect[localSlot] = &indirectBinding{
					stash: res.module.env,
					idx:   targetSlot,
					isVar: res.module.prg.localIsVar[res.bindingName],
				}
			}
		}
	}

	// Step 4: Initialize hoisted top-level function declarations (PC 0 .. moduleHalt)
	if m.prg.bodyStartPC > 1 {
		if err := r.runModuleCode(m, 0); err != nil {
			return err
		}
	}

	return nil
}

func (m *moduleInstance) ensureEnvAllocated() {
	if m.env == nil {
		env := &stash{
			values: make([]Value, m.prg.envSize),
			names:  m.prg.envNames,
			outer:  &m.r.global.stash,
		}
		env.values[m.prg.thisSlot] = _undefined
		for _, slot := range m.prg.varSlots {
			env.values[slot] = _undefined
		}
		m.env = env
	}
}

func (r *Runtime) prepareModuleEnv(m *moduleInstance) *stash {
	m.ensureEnvAllocated()
	return m.env
}

type resolvePair struct {
	mod  *moduleInstance
	name unistring.String
}

// resolveExport implements ECMA-262 15.2.1.16.3 ResolveExport(exportName, resolveSet).
// resolveSet is shared across recursive calls per the specification to prevent
// infinite recursion on cycles and exponential blowup on diamond export-* graphs.
func (m *moduleInstance) resolveExport(exportName unistring.String, resolveSet map[resolvePair]struct{}) (*resolvedExport, error) {
	if resolveSet == nil {
		resolveSet = make(map[resolvePair]struct{})
	}
	key := resolvePair{mod: m, name: exportName}
	if _, seen := resolveSet[key]; seen {
		return nil, nil
	}
	resolveSet[key] = struct{}{}

	for _, e := range m.prg.localExportEntries {
		if e.exportName == exportName {
			return &resolvedExport{module: m, bindingName: e.localName}, nil
		}
	}

	for _, e := range m.prg.indirectExportEntries {
		if e.exportName == exportName {
			imported, err := m.r.resolveImportedModule(m, e.moduleRequest)
			if err != nil {
				return nil, err
			}
			if e.isNamespace {
				return &resolvedExport{module: imported, bindingName: "*namespace*"}, nil
			}
			return imported.resolveExport(e.importName, resolveSet)
		}
	}

	if exportName == "default" {
		return nil, nil
	}

	var starResolution *resolvedExport
	for _, e := range m.prg.starExportEntries {
		imported, err := m.r.resolveImportedModule(m, e.moduleRequest)
		if err != nil {
			return nil, err
		}
		res, err := imported.resolveExport(exportName, resolveSet)
		if err != nil {
			return nil, err
		}
		if res == ambiguousExport {
			return ambiguousExport, nil
		}
		if res != nil {
			if starResolution == nil {
				starResolution = res
			} else if res.module != starResolution.module || res.bindingName != starResolution.bindingName {
				return ambiguousExport, nil
			}
		}
	}
	return starResolution, nil
}

// getExportedNames implements ECMA-262 15.2.1.16.2 GetExportedNames(exportStarSet)
func (m *moduleInstance) getExportedNames(exportStarSet map[*moduleInstance]bool) ([]unistring.String, error) {
	if exportStarSet == nil {
		exportStarSet = make(map[*moduleInstance]bool)
	}
	if exportStarSet[m] {
		return nil, nil
	}
	exportStarSet[m] = true

	seen := make(map[unistring.String]struct{})
	var names []unistring.String
	add := func(n unistring.String) {
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			names = append(names, n)
		}
	}

	for _, e := range m.prg.localExportEntries {
		add(e.exportName)
	}
	for _, e := range m.prg.indirectExportEntries {
		add(e.exportName)
	}
	for _, e := range m.prg.starExportEntries {
		requested, err := m.r.resolveImportedModule(m, e.moduleRequest)
		if err != nil {
			return nil, err
		}
		starNames, err := requested.getExportedNames(exportStarSet)
		if err != nil {
			return nil, err
		}
		for _, n := range starNames {
			if n != "default" {
				add(n)
			}
		}
	}
	return names, nil
}

// evaluateModule implements ECMA-262 15.2.1.16.5 Evaluate()
func (r *Runtime) evaluateModule(m *moduleInstance) (retErr error) {
	if m.status == moduleEvaluated {
		return m.evalError
	}
	if m.status == moduleEvaluating {
		return fmt.Errorf("module '%s' is already evaluating", m.prg.name)
	}
	if m.status != moduleLinked {
		return fmt.Errorf("module '%s' is not linked", m.prg.name)
	}
	var stack []*moduleInstance
	succeeded := false
	defer func() {
		if !succeeded {
			// If evaluation failed with a catchable JS exception, record evalError per ECMA-262.
			// If evaluation aborted due to an uncatchable host error (e.g. InterruptedError)
			// or a Go panic, revert evaluating modules back to moduleLinked so they are not
			// permanently poisoned in this runtime.
			recordErr := retErr != nil && !isUncatchableException(retErr)
			for _, mod := range stack {
				if mod.status == moduleEvaluating {
					if recordErr {
						mod.status = moduleEvaluated
						mod.evalError = retErr
					} else {
						mod.status = moduleLinked
					}
				}
			}
			if m.status == moduleEvaluating {
				if recordErr {
					m.status = moduleEvaluated
					m.evalError = retErr
				} else {
					m.status = moduleLinked
				}
			}
		}
	}()
	if _, err := r.innerModuleEvaluation(m, &stack, 0); err != nil {
		retErr = err
		return retErr
	}
	succeeded = true
	return nil
}

func (r *Runtime) innerModuleEvaluation(m *moduleInstance, stack *[]*moduleInstance, index int) (int, error) {
	if m.status == moduleEvaluated {
		if m.evalError != nil {
			return index, m.evalError
		}
		return index, nil
	}
	if m.status == moduleEvaluating {
		return index, nil
	}
	if m.status != moduleLinked || m.env == nil {
		return index, fmt.Errorf("module '%s' is not linked", m.prg.name)
	}

	m.status = moduleEvaluating
	m.dfsIndex = index
	m.dfsAncestorIndex = index
	index++
	*stack = append(*stack, m)

	for _, req := range m.prg.requestedModules {
		required, err := r.resolveImportedModule(m, req)
		if err != nil {
			return index, err
		}
		index, err = r.innerModuleEvaluation(required, stack, index)
		if err != nil {
			return index, err
		}
		if required.status == moduleEvaluating {
			if required.dfsAncestorIndex < m.dfsAncestorIndex {
				m.dfsAncestorIndex = required.dfsAncestorIndex
			}
		}
	}

	if err := r.runModuleCode(m, m.prg.bodyStartPC); err != nil {
		return index, err
	}

	if m.dfsAncestorIndex == m.dfsIndex {
		for {
			n := len(*stack) - 1
			required := (*stack)[n]
			*stack = (*stack)[:n]
			required.status = moduleEvaluated
			if required == m {
				break
			}
		}
	}

	return index, nil
}

func (r *Runtime) runModuleCode(m *moduleInstance, startPC int) (err error) {
	vm := r.vm
	recursive := len(vm.callStack) > 0
	savedStash := vm.stash
	defer func() {
		if recursive {
			vm.sp -= 2
			vm.popCtx()
		} else {
			vm.stash = savedStash
			vm.callStack = vm.callStack[:len(vm.callStack)-1]
		}
		if x := recover(); x != nil {
			if ex := asUncatchableException(x); ex != nil {
				err = ex
				if len(vm.callStack) == 0 {
					r.leaveAbrupt()
				}
			} else {
				panic(x)
			}
		}
	}()
	if recursive {
		vm.pushCtx()
		vm.stash = m.env
		vm.privEnv = nil
		vm.newTarget = nil
		vm.args = 0
		sp := vm.sp
		vm.stack.expand(sp + 1)
		vm.stack[sp] = _undefined // 'callee'
		vm.stack[sp+1] = _undefined
		vm.sb = sp + 1
		vm.sp = sp + 2
	} else {
		vm.callStack = append(vm.callStack, context{})
		vm.stash = m.env
	}
	vm.prg = m.prg.prg
	vm.pc = startPC
	vm.result = _undefined
	ex := vm.runTry()
	if ex != nil {
		err = ex
	}
	if recursive {
		vm.clearStack()
	} else {
		vm.prg = nil
		vm.sb = -1
	}
	return err
}

func compareUTF16(a, b unistring.String) int {
	sa := stringValueFromRaw(a)
	sb := stringValueFromRaw(b)
	return sa.CompareTo(sb)
}

func (r *Runtime) getModuleNamespace(m *moduleInstance) (*Object, error) {
	if m.namespace != nil {
		return m.namespace, nil
	}
	exportedNames, err := m.getExportedNames(nil)
	if err != nil {
		return nil, err
	}
	var unambiguous []unistring.String
	resolved := make(map[unistring.String]*resolvedExport)
	for _, name := range exportedNames {
		res, err := m.resolveExport(name, nil)
		if err != nil {
			return nil, err
		}
		if res != nil && res != ambiguousExport {
			unambiguous = append(unambiguous, name)
			resolved[name] = res
		}
	}
	sort.Slice(unambiguous, func(i, j int) bool {
		return compareUTF16(unambiguous[i], unambiguous[j]) < 0
	})
	m.namespace = r.newModuleNamespaceObject(m, unambiguous, resolved)
	for _, res := range resolved {
		if res.bindingName == "*namespace*" && res.module != m {
			if _, err := r.getModuleNamespace(res.module); err != nil {
				m.namespace = nil
				return nil, err
			}
		}
	}
	return m.namespace, nil
}
