package ctxthread

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Why work must not end with the caller's context, for outlives.
const (
	whyReturned = "in a closure that runs after the call returns"
	whyDeferred = "in deferred cleanup, which must run even once the work is cancelled"
	whyShutdown = "in a call that shuts down what the context belongs to"
)

// outlives returns why the work at the call atop stack must not end with
// the caller's context, or "": it is handed to a call that stops or exits
// (cancelling the context part way), or sits in a deferred call or in a
// closure the function returns. Passing the context itself there cuts the
// work short; context.WithoutCancel keeps its values and drops only that.
func outlives(pass *analysis.Pass, stack []ast.Node) string {
	if parent, ok := parentCall(stack); ok && stops(parent.Fun) {
		return whyShutdown
	}
	for i := len(stack) - 2; i > 0; i-- {
		switch stack[i].(type) {
		case *ast.DeferStmt:
			return whyDeferred
		case *ast.FuncLit:
			if returned(pass, stack, i) {
				return whyReturned
			}
		case *ast.FuncDecl:
			return ""
		}
	}
	return ""
}

// returned reports whether the function literal at stack[i] is returned
// by the function around it, directly or through the variable it is
// assigned to.
func returned(pass *analysis.Pass, stack []ast.Node, i int) bool {
	lit := stack[i]
	switch p := stack[i-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.AssignStmt:
		for j, r := range p.Rhs {
			if r != lit || j >= len(p.Lhs) {
				continue
			}
			id, ok := p.Lhs[j].(*ast.Ident)
			outer := innermostFunc(stack[:i])
			return ok && outer >= 0 && returnsVar(pass, stack[outer], pass.TypesInfo.ObjectOf(id))
		}
	}
	return false
}

// returnsVar reports whether a return statement of fn, not of a function
// literal inside it, returns v.
func returnsVar(pass *analysis.Pass, fn ast.Node, v types.Object) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return n == fn
		case *ast.ReturnStmt:
			for _, r := range x.Results {
				if id, ok := ast.Unparen(r).(*ast.Ident); ok && pass.TypesInfo.Uses[id] == v {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// rootOf returns the context.Background or context.TODO call e derives
// from through package context's With functions, as "context.Background",
// or "".
func rootOf(pass *analysis.Pass, e ast.Expr) string {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return ""
	}
	switch {
	case isContextFunc(pass, call, "Background", "TODO"):
		return "context." + typeutil.Callee(pass.TypesInfo, call).Name()
	case len(call.Args) > 0 && isContextFunc(pass, call, "WithCancel", "WithCancelCause", "WithTimeout",
		"WithTimeoutCause", "WithDeadline", "WithDeadlineCause", "WithValue", "WithoutCancel"):
		return rootOf(pass, call.Args[0])
	}
	return ""
}

// rootedLocal reports whether v is a local variable every assignment of
// which, in the outermost function of stack, derives from
// context.Background or context.TODO: a root the function made itself, so
// passing it on still drops the caller's context.
func rootedLocal(pass *analysis.Pass, stack []ast.Node, v *types.Var) bool {
	outer := outermostFunc(stack)
	if outer < 0 {
		return false
	}
	n, rooted := 0, 0
	ast.Inspect(stack[outer], func(node ast.Node) bool {
		var lhs, rhs []ast.Expr
		switch x := node.(type) {
		case *ast.AssignStmt:
			lhs, rhs = x.Lhs, x.Rhs
		case *ast.ValueSpec:
			for _, id := range x.Names {
				lhs = append(lhs, id)
			}
			rhs = x.Values
		default:
			return true
		}
		for i, l := range lhs {
			if id, ok := l.(*ast.Ident); ok && pass.TypesInfo.ObjectOf(id) == v {
				n++
				if value := valueFor(len(lhs), rhs, i); value != nil && rootOf(pass, value) != "" {
					rooted++
				}
			}
		}
		return true
	})
	return n > 0 && n == rooted
}

// cancelStored reports whether the call atop stack is the parent of
// context.WithCancel whose cancel func the function stores in a field, a
// map or a struct literal: the struct owns the lifetime, which no one
// caller's context should end.
func cancelStored(pass *analysis.Pass, stack []ast.Node) bool {
	n := len(stack)
	if n < 3 {
		return false
	}
	assign, ok := stack[n-3].(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != 2 || len(assign.Rhs) != 1 {
		return false
	}
	switch c := assign.Lhs[1].(type) {
	case *ast.SelectorExpr, *ast.IndexExpr:
		return true
	case *ast.Ident:
		fn := innermostFunc(stack)
		return fn >= 0 && storedIn(pass, stack[fn], pass.TypesInfo.ObjectOf(c))
	}
	return false
}

// storedIn reports whether fn puts v in a struct literal, or assigns it to
// a field or a map or slice element.
func storedIn(pass *analysis.Pass, fn ast.Node, v types.Object) bool {
	is := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && v != nil && pass.TypesInfo.Uses[id] == v
	}
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			for _, e := range x.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					e = kv.Value
				}
				found = found || is(e)
			}
		case *ast.AssignStmt:
			for i, r := range x.Rhs {
				if len(x.Lhs) != len(x.Rhs) {
					break
				}
				switch x.Lhs[i].(type) {
				case *ast.SelectorExpr, *ast.IndexExpr:
					found = found || is(r)
				}
			}
		}
		return !found
	})
	return found
}

// callersLackContext reports whether most calls in the package to decl
// have no context (or request) in scope: the wrapper is the convenience
// they need, and deleting it would move context.Background into each.
func callersLackContext(pass *analysis.Pass, decl *ast.FuncDecl, ctxType types.Type, files []*ast.File) bool {
	fn, ok := pass.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return false
	}
	has := func(v *types.Var) bool { return implements(v.Type(), ctxType) || isRequest(v.Type()) }
	with, without := 0, 0
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && typeutil.Callee(pass.TypesInfo, call) == fn {
				if visibleVar(pass, call.Pos(), nil, has) != "" {
					with++
				} else {
					without++
				}
			}
			return true
		})
	}
	return without > with
}

// funcDecls maps each function and method declared in files to its
// declaration.
func funcDecls(pass *analysis.Pass, files []*ast.File) map[*types.Func]*ast.FuncDecl {
	out := map[*types.Func]*ast.FuncDecl{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					out[fn] = fd
				}
			}
		}
	}
	return out
}
