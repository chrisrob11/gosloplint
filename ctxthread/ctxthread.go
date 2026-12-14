// Package ctxthread defines an Analyzer that reports where code does not
// thread its context.Context from the caller.
//
// A context carries the caller's deadline, cancellation and trace. Code that
// makes its own loses all three without a visible sign, and code that hides
// one in a struct or a global, or uses it to pass values, makes the data flow
// invisible at the call site.
//
// Reported, in non-test files of non-main packages, skipping generated files:
//   - a call to context.Background or context.TODO;
//   - each use of a package-level variable initialised by one of them;
//   - a struct field of type context.Context, embedded or named;
//   - a call to context.WithValue;
//   - a call to the Value method of a context.Context.
//
// Package main and tests are where a context legitimately starts, so they
// are skipped.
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
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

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
		Doc:  "ctxthread: report a context created from nothing, stored in a struct or global, or used as a value bag\n\nReports context.Background and context.TODO, uses of a package-level variable holding one, struct fields of type context.Context, context.WithValue, and ctx.Value, in non-test, non-generated files outside package main. With -capability and -openers it checks another capability type instead: an opener called inside a function that received one, and (unless -nested-only) any other opener call.",
		URL:  "https://github.com/chrisrob11/gosloplint#ctxthread",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		return run(pass, s)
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

func run(pass *analysis.Pass, s *Settings) (any, error) {
	if pass.Pkg.Name() == "main" {
		return nil, nil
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
		return nil, nil
	}
	standins := standinVars(pass, files)
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.StructType:
				checkStruct(pass, x)
			case *ast.CallExpr:
				checkCall(pass, x)
			case *ast.Ident:
				if v, ok := pass.TypesInfo.Uses[x].(*types.Var); ok && standins[v] {
					pass.Reportf(x.Pos(), "%s holds a context made from nothing: thread the caller's ctx instead", x.Name)
				}
			}
			return true
		})
	}
	return nil, nil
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

func checkStruct(pass *analysis.Pass, st *ast.StructType) {
	for _, field := range st.Fields.List {
		if !isContextType(pass.TypesInfo.TypeOf(field.Type)) {
			continue
		}
		const msg = "context.Context stored in a struct: pass ctx as the first parameter of each call instead"
		if len(field.Names) == 0 {
			pass.Reportf(field.Pos(), msg)
		}
		for _, name := range field.Names {
			pass.Reportf(name.Pos(), msg)
		}
	}
}

func checkCall(pass *analysis.Pass, call *ast.CallExpr) {
	switch {
	case isContextFunc(pass, call, "Background", "TODO"):
		fn := typeutil.Callee(pass.TypesInfo, call)
		pass.Reportf(call.Pos(), "context.%s creates a context from nothing: take ctx from the caller", fn.Name())
	case isContextFunc(pass, call, "WithValue"):
		pass.Reportf(call.Pos(), "context.WithValue uses the context as a value bag: pass the value as a parameter")
	case isContextValue(pass, call):
		pass.Reportf(call.Pos(), "ctx.Value reads from the context as a value bag: pass the value as a parameter")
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
