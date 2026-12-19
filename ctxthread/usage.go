package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// runs is how the package runs some of its functions, which decides whose
// context they can be given.
type runs struct {
	// once are the arguments of sync.OnceFunc, OnceValue, OnceValues and
	// Once.Do: what runs there runs once for the process, for no one caller.
	once []ast.Expr
	// gone are the functions, and variables holding one, started with go or
	// called from a function literal that is.
	gone map[types.Object]bool
}

// howRun collects the runs of files.
func howRun(pass *analysis.Pass, files []*ast.File) *runs {
	out := &runs{gone: map[types.Object]bool{}}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if isOnce(pass, x) {
					out.once = append(out.once, x.Args...)
				}
			case *ast.GoStmt:
				out.gone[calleeObject(pass, x.Call)] = true
				if lit, ok := ast.Unparen(x.Call.Fun).(*ast.FuncLit); ok {
					ast.Inspect(lit.Body, func(n ast.Node) bool {
						if call, ok := n.(*ast.CallExpr); ok {
							out.gone[calleeObject(pass, call)] = true
						}
						return true
					})
				}
			}
			return true
		})
	}
	delete(out.gone, nil)
	return out
}

// isOnce reports whether call runs its argument at most once: sync.OnceFunc,
// OnceValue, OnceValues or Once.Do.
func isOnce(pass *analysis.Pass, call *ast.CallExpr) bool {
	f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == "sync" &&
		slices.Contains([]string{"OnceFunc", "OnceValue", "OnceValues", "Do"}, f.Name())
}

// calleeObject is the function, or the variable holding one, that call
// calls, or nil.
func calleeObject(pass *analysis.Pass, call *ast.CallExpr) types.Object {
	switch o := typeutil.Callee(pass.TypesInfo, call).(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o
	}
	return nil
}

// inOnce reports whether n is, or sits in, what runs once for the process.
func (r *runs) inOnce(n ast.Node) bool {
	return slices.ContainsFunc(r.once, func(e ast.Expr) bool { return e.Pos() <= n.Pos() && n.End() <= e.End() })
}

// onceOnly reports whether every use of fn, an unexported function of the
// package, is run once for the process: a context of one caller, cancelled,
// would leave its failure as the answer every later caller gets.
func onceOnly(pass *analysis.Pass, fn *types.Func, st *state) bool {
	u := st.uses[fn]
	if u == nil || fn.Exported() || st.visiting[fn] {
		return false
	}
	st.visiting[fn] = true
	defer delete(st.visiting, fn)
	elsewhere := func(s callSite) bool { return !s.once }
	return !slices.ContainsFunc(u.values, elsewhere) && !slices.ContainsFunc(u.calls, func(s callSite) bool {
		if s.once {
			return false
		}
		if s.in == nil {
			return true
		}
		in, ok := pass.TypesInfo.Defs[s.in.Name].(*types.Func)
		return !ok || !onceOnly(pass, in, st)
	})
}

// enclosing is the function around the call atop stack, or the package
// variable holding the function literal it sits in, or nil.
func enclosing(pass *analysis.Pass, stack []ast.Node) types.Object {
	i := outermostFunc(stack)
	if decl, ok := stack[i].(*ast.FuncDecl); ok {
		return pass.TypesInfo.Defs[decl.Name]
	}
	spec, ok := stack[i-1].(*ast.ValueSpec)
	if !ok {
		return nil
	}
	if at := slices.Index(spec.Values, stack[i].(ast.Expr)); at >= 0 && at < len(spec.Names) {
		return pass.TypesInfo.Defs[spec.Names[at]]
	}
	return nil
}

// builtRequest reports whether the function around the call atop stack makes
// v, an *http.Request, itself: with http.NewRequest or http.ReadRequest its
// context is context.Background, not one a caller hands down.
func builtRequest(pass *analysis.Pass, stack []ast.Node, v *types.Var) bool {
	found := false
	ast.Inspect(stack[outermostFunc(stack)], func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			return !found
		}
		id, ok := as.Lhs[0].(*ast.Ident)
		call, isCall := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
		if ok && isCall && pass.TypesInfo.ObjectOf(id) == v {
			f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
			found = found || ok && f.Signature().Recv() == nil && f.Pkg() != nil &&
				(f.Pkg().Path() == "net/http" || f.Pkg().Path() == "net/http/httptest")
		}
		return !found
	})
	return found
}

// besideDone looks for a select that waits for the context made atop stack
// and, in a case of its own, for another context in scope. With the two
// joined, one cancellation makes both cases ready and select picks either.
// timer reports that such a select is all the made context is for: it is a
// timer, and the other context's end is handled.
func besideDone(pass *analysis.Pass, stack []ast.Node) (found, timer bool) {
	for {
		parent, ok := parentCall(stack)
		if !ok || !isContextFunc(pass, parent, derivers...) {
			break
		}
		stack = stack[:len(stack)-1]
	}
	v := assignedTo(pass, stack)
	fn := innermostFunc(stack)
	if v == nil || fn < 0 {
		return false, false
	}
	uses, waits := 0, 0
	ast.Inspect(stack[fn], func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if pass.TypesInfo.Uses[x] == v {
				uses++
			}
		case *ast.SelectStmt:
			own, other := 0, 0
			for _, c := range x.Body.List {
				comm := c.(*ast.CommClause).Comm
				switch {
				case comm == nil || !receivesDone(pass, comm):
				case mentions(pass, comm, v):
					own++
				default:
					other++
				}
			}
			if own > 0 && other > 0 {
				waits += own
			}
		}
		return true
	})
	return waits > 0, waits > 0 && waits == uses
}

// reassignedBy names the function, other than init, that assigns v, a
// package-level context, again, or is "".
func reassignedBy(pass *analysis.Pass, v types.Object, files []*ast.File) string {
	for _, f := range files {
		for _, d := range f.Decls {
			decl, ok := d.(*ast.FuncDecl)
			if !ok || decl.Body == nil || decl.Recv == nil && decl.Name.Name == "init" {
				continue
			}
			found := false
			ast.Inspect(decl.Body, func(n ast.Node) bool {
				if as, ok := n.(*ast.AssignStmt); ok {
					id, ok := as.Lhs[0].(*ast.Ident)
					found = found || ok && v != nil && pass.TypesInfo.Uses[id] == v
				}
				return !found
			})
			if found {
				return decl.Name.Name
			}
		}
	}
	return ""
}

// packageLifetime reports whether the call atop stack roots a context whose
// cancel func is put in a package-level variable.
func packageLifetime(pass *analysis.Pass, stack []ast.Node) bool {
	if !lifetimeRoot(pass, stack) || len(stack) < 3 {
		return false
	}
	as, ok := stack[len(stack)-3].(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 2 {
		return false
	}
	id, ok := as.Lhs[1].(*ast.Ident)
	obj := pass.TypesInfo.ObjectOf(id)
	return ok && obj != nil && obj.Parent() == pass.Pkg.Scope()
}

// importable reports whether other modules can import the package: what it
// exports is then an API no search of this module shows every use of.
func importable(pass *analysis.Pass) bool {
	return !slices.Contains(strings.Split(pass.Pkg.Path(), "/"), "internal")
}
