package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// callSite is one place the package uses a function.
type callSite struct {
	// in is the function declaration around the use, or nil.
	in *ast.FuncDecl
	// hasContext is whether a context is at hand there: one in scope or a
	// request, or, for a call, a cobra command or testing value. Where a
	// func is only wired to a command, the command's context is still nil.
	hasContext bool
	// once is whether it runs once for the process (sync.OnceValue).
	once bool
	// late says that a call there runs once a context may have ended, or
	// is "".
	late string
}

// contextInterface returns context.Context, from the package's imports, or
// nil when it does not import package context.
func contextInterface(pass *analysis.Pass) types.Type {
	for _, p := range pass.Pkg.Imports() {
		if p.Path() == "context" {
			return p.Scope().Lookup("Context").Type()
		}
	}
	return nil
}

// uses are the places the package calls a function, and those it hands it
// on as a value.
type uses struct {
	calls, values []callSite
}

// functionUses maps each function and method of the package to where files
// use it. A use in var _ = f keeps f alive and fixes nothing.
func functionUses(pass *analysis.Pass, files []*ast.File, r *runs) map[*types.Func]*uses {
	out := map[*types.Func]*uses{}
	ctxType := contextInterface(pass)
	if ctxType == nil {
		return out
	}
	called, late := map[*ast.Ident]bool{}, lateCalls(pass, files)
	scan := func(d ast.Decl) {
		in, _ := d.(*ast.FuncDecl)
		ast.Inspect(d, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				if !slices.ContainsFunc(x.Names, func(id *ast.Ident) bool { return id.Name != "_" }) {
					return false
				}
				if x.Type == nil { // a test seam, var probe = probeTCP: its type follows the function's
					for _, v := range x.Values {
						if id, ok := ast.Unparen(v).(*ast.Ident); ok {
							called[id] = true
						}
					}
				}
			case *ast.CallExpr:
				switch fun := ast.Unparen(x.Fun).(type) {
				case *ast.Ident:
					called[fun] = true
				case *ast.SelectorExpr:
					called[fun.Sel] = true
				}
			case *ast.Ident:
				fn, ok := pass.TypesInfo.Uses[x].(*types.Func)
				if !ok || fn.Pkg() != pass.Pkg {
					return true
				}
				u := out[fn.Origin()]
				if u == nil {
					u = &uses{}
					out[fn.Origin()] = u
				}
				has := visibleVar(pass, x.Pos(), nil, func(v *types.Var) bool {
					t := v.Type()
					return implements(t, ctxType) || isRequest(t) || called[x] && (isCobraCommand(t) || isTestingTB(t))
				}) != nil
				site := callSite{in: in, hasContext: has, once: r.inOnce(x), late: late[x]}
				if called[x] {
					u.calls = append(u.calls, site)
				} else {
					u.values = append(u.values, site)
				}
			}
			return true
		})
	}
	for _, f := range files {
		for _, d := range f.Decls {
			scan(d)
		}
	}
	return out
}

// noRoom says why decl cannot be given a context parameter, or "": an
// interface of another module requires its signature, it is handed on as a
// func value where no context is in scope, or every call of it sits in a
// function that cannot be given one either.
func noRoom(pass *analysis.Pass, decl *ast.FuncDecl, st *state) string {
	fn, ok := pass.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return ""
	}
	if i := requiredBy(pass, decl, st); i != "" {
		return "whose signature " + i + " sets"
	}
	u := st.uses[fn]
	if u == nil {
		return ""
	}
	if slices.ContainsFunc(u.values, func(s callSite) bool { return !s.hasContext }) {
		return "which is used as a func value, so its type is set by what takes it"
	}
	if fn.Exported() || st.visiting[fn] || len(u.values) > 0 || len(u.calls) == 0 {
		return ""
	}
	st.visiting[fn] = true
	defer delete(st.visiting, fn)
	if slices.ContainsFunc(u.calls, func(s callSite) bool { return s.hasContext || s.in == nil || noRoom(pass, s.in, st) == "" }) {
		return ""
	}
	return "whose callers have no context to hand down: an interface or a func type sets their signatures"
}

// requiredBy names the interface of another module that requires the
// method decl of its type, as io.Writer does Write, or returns "".
func requiredBy(pass *analysis.Pass, decl *ast.FuncDecl, st *state) string {
	if decl.Recv == nil {
		return ""
	}
	named := receiverNamed(pass, decl)
	if named == nil {
		return ""
	}
	foreign := slices.DeleteFunc(slices.Clone(pass.Pkg.Imports()), func(p *types.Package) bool { return modrel.Owns(pass, p) })
	tn := implementsIn(foreign, named, func(iface *types.Interface) bool { return hasMethod(iface, decl.Name.Name) })
	if tn == nil {
		for _, h := range st.handed {
			if h.named == named && hasMethod(h.iface.Underlying().(*types.Interface), decl.Name.Name) {
				tn = h.iface.Obj()
			}
		}
	}
	if tn == nil {
		return ""
	}
	return tn.Pkg().Name() + "." + tn.Name()
}

// adapts reports whether decl's whole body hands the context call makes to
// one function of this module: all a method whose interface leaves no room
// for a context can do beside its context-taking twin.
func adapts(pass *analysis.Pass, decl *ast.FuncDecl, call *ast.CallExpr) bool {
	outer, ok := onlyCall(decl)
	if !ok || !slices.Contains(outer.Args, ast.Expr(call)) {
		return false
	}
	fn, ok := typeutil.Callee(pass.TypesInfo, outer).(*types.Func)
	return ok && modrel.Owns(pass, fn.Pkg())
}
