// Package ctxthread defines an Analyzer that reports where code does not
// thread its context.Context from the caller.
//
// A context carries the caller's deadline, cancellation and trace. Code that
// makes its own loses all three without a visible sign, and code that hides
// one in a struct or a global, or uses it to pass values, makes the data flow
// invisible at the call site.
//
// Reported, in non-test files of non-main packages, skipping generated files,
// each under the check (the finding's category) whose fix fits it:
//   - a call to context.Background or context.TODO: background-in-scope
//     when a context (or an *http.Request) is already in scope,
//     background-nil-fallback where the context in scope is nil (`if ctx
//     == nil`, the else of `if ctx != nil`), background-wrapper for a
//     function F that only calls FContext with one (unless F is marked
//     Deprecated:), background-cobra inside a function with a
//     *cobra.Command parameter, background-test inside one with a
//     testing.TB, background-init in init, background-global in a
//     package-level variable, and background otherwise. ctx itself is
//     offered only where the function returns the error of a cancelled call;
//     elsewhere context.WithoutCancel(ctx), as a cancel would pass for an
//     answer;
//   - each use of a package-level variable initialised by one of them:
//     background-global;
//   - a named context.Context field of an exported type that the package
//     fills with a context made from nothing: struct-field. A
//     struct holding a caller's context (per call, request or connection,
//     a work item, a lifetime set by Start) is not reported, nor one that
//     also holds a cancel func or is sent on a channel;
//   - context.WithValue and ctx.Value with a key of a built-in or unnamed
//     type: basic-key;
//   - ctx.Value outside a small accessor: value-outside-accessor;
//     context.WithValue outside a small setter: withvalue-outside-setter.
//     The one read, or write, of a key beside its declaration is neither.
//     In either, a key of an exported type of this package is exported-key,
//     once per type.
//
// Package main and tests are where a context legitimately starts, so they
// are skipped, and so are shapes where the Go is already right (Background
// in t.Cleanup or a bounded Shutdown, a wrapper an imported interface
// requires, a context its type gives out, work only a sync.Once runs): docs/analyzers/ctxthread.md
// lists them.
//
// # Another capability
//
// The same rule holds for any value a caller hands down to scope the work
// it asks for: a transaction, a session, a tenant handle. With -capability
// set to a named type (pkg/path.Type) and -openers to the functions or
// methods that create one (pkg/path.Func, pkg/path.Type.Method), ctxthread
// checks that type instead of context.Context and reports, in the same
// files:
//   - a call to an opener in a function that received the capability (a
//     parameter of the type, or a pointer to it, of the function or of a
//     function literal it sits in): a second, nested capability where the
//     one in hand should have been used. For a transaction, the inner work
//     commits on its own and escapes the caller's;
//   - any other call to an opener: a capability created from nothing where
//     one could have been received. -nested-only turns this off, for a
//     capability such as a transaction that many entry points rightly open.
//
// In that mode the context checks (stored in a struct, WithValue, Value)
// do not run: they are about contexts. With no -capability, ctxthread
// checks context.Context exactly as described above.
package ctxthread

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// The checks, each a finding's category.
const (
	Background             = "background"
	BackgroundInScope      = "background-in-scope"
	BackgroundNilFallback  = "background-nil-fallback"
	BackgroundWrapper      = "background-wrapper"
	BackgroundCobra        = "background-cobra"
	BackgroundTest         = "background-test"
	BackgroundInit         = "background-init"
	BackgroundGlobal       = "background-global"
	StructField            = "struct-field"
	BasicKey               = "basic-key"
	ExportedKey            = "exported-key"
	ValueOutsideAccessor   = "value-outside-accessor"
	WithValueOutsideSetter = "withvalue-outside-setter"
)

// Checks is every check of the context mode.
var Checks = []string{
	Background, BackgroundInScope, BackgroundNilFallback, BackgroundWrapper, BackgroundCobra,
	BackgroundTest, BackgroundInit, BackgroundGlobal, StructField, BasicKey, ExportedKey,
	ValueOutsideAccessor, WithValueOutsideSetter,
}

// Analyzer reports contexts created from nothing, stored, or used as a value
// bag, or with -capability another capability created from nothing or
// opened again inside a function that received one. New builds one with
// explicit settings instead of flags.
var Analyzer = newAnalyzer(&Settings{}, true)

// Settings configures an Analyzer built by New. The zero Settings checks
// context.Context.
type Settings struct {
	// Capability is the named type checked instead of context.Context, as
	// pkg/path.Type. Empty means context.Context and its checks.
	Capability string
	// Openers are the functions and methods that create a Capability, as
	// pkg/path.Func or pkg/path.Type.Method. Required with Capability.
	Openers []string
	// NestedOnly reports only an opener called inside a function that
	// received the capability.
	NestedOnly bool
}

// Validate reports a capability that is not pkg/path.Type, a capability
// without openers, an opener that is not qualified, and openers or
// NestedOnly without a capability.
func (s Settings) Validate() error {
	if s.Capability == "" {
		if len(s.Openers) > 0 || s.NestedOnly {
			return errors.New("openers and nested-only need a capability")
		}
		return nil
	}
	if !qualified(s.Capability) {
		return fmt.Errorf("capability %q: want pkg/path.Type", s.Capability)
	}
	if len(s.Openers) == 0 {
		return fmt.Errorf("capability %s: needs openers, the functions or methods that create one", s.Capability)
	}
	for _, o := range s.Openers {
		if !qualified(o) {
			return fmt.Errorf("opener %q: want pkg/path.Func or pkg/path.Type.Method", o)
		}
	}
	return nil
}

// qualified reports whether name has a package path and a name after it.
func qualified(name string) bool {
	i := strings.LastIndex(name, "/")
	dot := strings.Index(name[i+1:], ".")
	return dot > 0 && !strings.HasSuffix(name, ".")
}

// New returns a ctxthread Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("ctxthread.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlags bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "ctxthread",
		Doc:  "ctxthread: report a context created from nothing, stored in a struct or global, or used as a value bag\n\nChecks: background, background-in-scope, background-nil-fallback, background-wrapper, background-cobra, background-test, background-init, background-global, struct-field, basic-key, exported-key, value-outside-accessor, withvalue-outside-setter. Reports context.Background and context.TODO, uses of a package-level variable holding one, struct fields of type context.Context (unless the struct holds its cancel func or is sent on a channel), context.WithValue outside a small setter and ctx.Value outside a small accessor, and keys of a built-in type, in non-test, non-generated files outside package main. With -capability and -openers it checks another capability type instead: an opener called inside a function that received one, and (unless -nested-only) any other opener call.",
		URL:  "https://github.com/chrisrob11/gosloplint#ctxthread",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		run(pass, s)
		return nil, nil
	}
	if withFlags {
		a.Flags.StringVar(&s.Capability, "capability", "",
			"a named type, pkg/path.Type, to check instead of context.Context")
		a.Flags.Var(listflag.List{Items: &s.Openers}, "openers",
			"with -capability, comma-separated functions and methods that create one: pkg/path.Func or pkg/path.Type.Method")
		a.Flags.BoolVar(&s.NestedOnly, "nested-only", false,
			"with -capability, report only an opener called inside a function that received one")
	}
	return a
}

func run(pass *analysis.Pass, s *Settings) {
	if pass.Pkg.Name() == "main" {
		return
	}
	var files []*ast.File
	for _, f := range pass.Files {
		name := pass.Fset.File(f.Pos()).Name()
		if !strings.HasSuffix(name, "_test.go") && !ast.IsGenerated(f) {
			files = append(files, f)
		}
	}
	if s.Capability != "" {
		for _, f := range files {
			checkCapability(pass, s, f)
		}
		return
	}
	st := &state{
		files:    files,
		standins: standinVars(pass, files),
		methods:  methodDecls(pass, files),
		funcs:    funcDecls(pass, files),
		keys:     map[types.Object]bool{},
		keyUses:  contextKeyUses(pass, files),
		runs:     howRun(pass, files),
		helpers:  keyHelpers(pass, files),
		visiting: map[*types.Func]bool{},

		fieldReported: map[*types.Var]bool{},
		placeholders:  placeholders(pass, files),
		handed:        handOvers(pass, files),
	}
	st.uses = functionUses(pass, files, st.runs)
	st.sentinels = sentinels(pass, files, st.standins)
	names := structNames(pass, files)
	sent := sentOnChannels(pass)
	made := madeFromNothing(pass, files, st.standins)
	ins := inspector.New(files)
	ins.Preorder([]ast.Node{(*ast.StructType)(nil)}, func(n ast.Node) {
		x := n.(*ast.StructType)
		checkStruct(pass, x, names[x], sent, st.methods, made, st.fieldReported)
	})
	kinds := []ast.Node{(*ast.CallExpr)(nil), (*ast.Ident)(nil)}
	ins.WithStack(kinds, func(n ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return true
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			checkCall(pass, x, stack, st)
		case *ast.Ident:
			if v, ok := pass.TypesInfo.Uses[x].(*types.Var); ok && st.standins[v] && !st.sentinels[v] {
				report(pass, x, BackgroundGlobal, x.Name+" holds a context made at import, which no caller can cancel: delete it and take ctx as the first parameter from the caller")
			}
		}
		return true
	})
}

// state is what one pass learns about the package before it reports.
type state struct {
	// files are the package's files ctxthread checks.
	files []*ast.File
	// funcs are the package's function and method declarations.
	funcs map[*types.Func]*ast.FuncDecl
	// keyUses counts how often the package reads and writes each context
	// key.
	keyUses map[types.Object]*keyUses
	// helpers are the accessors and setters the package has for each
	// context key, by its declaration and by its named type.
	helpers map[types.Object]*helperNames
	// runs is how the package runs its functions: once, or with go.
	runs *runs
	// uses are the places the package uses each of its functions, and
	// visiting those noRoom is now judging, so mutual callers end.
	uses     map[*types.Func]*uses
	visiting map[*types.Func]bool
	// standins are the package-level variables initialised by
	// context.Background or context.TODO; sentinels are those of them only
	// ever compared, never used as a context.
	standins, sentinels map[*types.Var]bool
	// methods are the method declarations of each named type.
	methods map[*types.TypeName][]*ast.FuncDecl
	// keys are the key declarations already reported as basic-key.
	keys map[types.Object]bool
	// fieldReported are the fields struct-field reports, so a Background
	// that fills one is not reported again.
	fieldReported map[*types.Var]bool
	// placeholders are the fields a function such as Start sets from the
	// context it is given.
	placeholders map[*types.Var]bool
	// handed are the package's types other modules take as an interface.
	handed []handedOver
	// ignored are the parsed files that the build constraints leave out,
	// and asserted the interfaces the package asserts to or exports, each
	// read when first asked for.
	ignored  map[string]*ast.File
	asserted []assertion
}

// sentinels returns the standins whose every use is an operand of == or
// !=: a marker value compared against, never a context work runs under.
func sentinels(pass *analysis.Pass, files []*ast.File, standins map[*types.Var]bool) map[*types.Var]bool {
	compared := map[*types.Var]int{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if bin, ok := n.(*ast.BinaryExpr); ok && (bin.Op == token.EQL || bin.Op == token.NEQ) {
				for _, e := range []ast.Expr{bin.X, bin.Y} {
					if id, ok := ast.Unparen(e).(*ast.Ident); ok {
						if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok && standins[v] {
							compared[v]++
						}
					}
				}
			}
			return true
		})
	}
	uses := map[*types.Var]int{}
	for _, obj := range pass.TypesInfo.Uses {
		if v, ok := obj.(*types.Var); ok && standins[v] {
			uses[v]++
		}
	}
	out := map[*types.Var]bool{}
	for v, n := range compared {
		if n == uses[v] {
			out[v] = true
		}
	}
	return out
}

// methodDecls maps each named type declared in files to its method
// declarations.
func methodDecls(pass *analysis.Pass, files []*ast.File) map[*types.TypeName][]*ast.FuncDecl {
	out := map[*types.TypeName][]*ast.FuncDecl{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil {
				continue
			}
			if n := receiverNamed(pass, fd); n != nil {
				out[n.Obj()] = append(out[n.Obj()], fd)
			}
		}
	}
	return out
}

// receiverNamed returns the named type a method declaration is declared on,
// or nil.
func receiverNamed(pass *analysis.Pass, fd *ast.FuncDecl) *types.Named {
	fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok || fn.Signature().Recv() == nil {
		return nil
	}
	t := types.Unalias(fn.Signature().Recv().Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, _ := t.(*types.Named)
	if n != nil {
		n = n.Origin()
	}
	return n
}

// report reports n under check, the message led by the check's name.
func report(pass *analysis.Pass, n ast.Node, check, msg string) {
	pass.Report(analysis.Diagnostic{Pos: n.Pos(), Category: check, Message: check + ": " + msg})
}

// standinVars returns the package-level variables initialised by
// context.Background or context.TODO.
func standinVars(pass *analysis.Pass, files []*ast.File) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, val := range vs.Values {
					call, ok := val.(*ast.CallExpr)
					if !ok || i >= len(vs.Names) || !isContextFunc(pass, call, "Background", "TODO") {
						continue
					}
					if v, ok := pass.TypesInfo.Defs[vs.Names[i]].(*types.Var); ok {
						out[v] = true
					}
				}
			}
		}
	}
	return out
}

// checkCall checks call, whose enclosing nodes are stack, outermost first.
func checkCall(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, st *state) {
	switch {
	case isContextFunc(pass, call, "Background", "TODO"):
		if check, msg := backgroundCase(pass, call, stack, st); check != "" {
			report(pass, call, check, msg)
		}
	case isContextFunc(pass, call, "WithValue") && len(call.Args) == 3:
		checkWithValue(pass, call, stack, st)
	case isContextValue(pass, call) && len(call.Args) == 1:
		checkValue(pass, call, stack, st)
	}
}

// isContextFunc reports whether call invokes one of the named package-level
// functions of package context.
func isContextFunc(pass *analysis.Pass, call *ast.CallExpr, names ...string) bool {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "context" || fn.Signature().Recv() != nil {
		return false
	}
	for _, n := range names {
		if fn.Name() == n {
			return true
		}
	}
	return false
}

// isContextValue reports whether call is the Value method of context.Context,
// on a context or on a type that embeds one. It is the only exported Value
// method in package context.
func isContextValue(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "context" && fn.Name() == "Value" &&
		fn.Signature().Recv() != nil
}

// isContextType reports whether t is context.Context.
func isContextType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "context" && obj.Name() == "Context"
}

// checkCapability reports, in f, each opener of s.Capability called inside a
// function that received one, and unless s.NestedOnly each other call.
func checkCapability(pass *analysis.Pass, s *Settings, f *ast.File) {
	short := s.Capability[strings.LastIndex(s.Capability, "/")+1:]
	// received holds, for each enclosing function, the name of its first
	// capability parameter, or "".
	var received []string
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		var ft *ast.FuncType
		var body *ast.BlockStmt
		switch x := n.(type) {
		case *ast.FuncDecl:
			ft, body = x.Type, x.Body
		case *ast.FuncLit:
			ft, body = x.Type, x.Body
		case *ast.CallExpr:
			checkOpener(pass, s, short, x, received)
			return true
		default:
			return true
		}
		if body == nil {
			return false
		}
		received = append(received, capabilityParam(pass, s.Capability, ft))
		ast.Inspect(body, walk)
		received = received[:len(received)-1]
		return false
	}
	ast.Inspect(f, walk)
}

func checkOpener(pass *analysis.Pass, s *Settings, short string, call *ast.CallExpr, received []string) {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || !slices.Contains(s.Openers, funcname.Key(fn)) {
		return
	}
	for i := len(received) - 1; i >= 0; i-- {
		if received[i] != "" {
			pass.Reportf(call.Pos(), "%s opens a new %s where %s, one already received, is in scope: use it, so this work joins the caller's instead of running on its own",
				funcname.Short(fn), short, received[i])
			return
		}
	}
	if !s.NestedOnly {
		pass.Reportf(call.Pos(), "%s creates a %s from nothing: take one from the caller", funcname.Short(fn), short)
	}
}

// capabilityParam returns the name of ft's first parameter of type
// capability or a pointer to it, or "".
func capabilityParam(pass *analysis.Pass, capability string, ft *ast.FuncType) string {
	for _, field := range ft.Params.List {
		if !isNamed(pass.TypesInfo.TypeOf(field.Type), capability) {
			continue
		}
		for _, name := range field.Names {
			if name.Name != "_" {
				return name.Name
			}
		}
	}
	return ""
}

// isNamed reports whether t, or what t points to, is the named type name
// (pkg/path.Type).
func isNamed(t types.Type, name string) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	obj := n.Origin().Obj()
	return obj.Pkg().Path()+"."+obj.Name() == name
}
