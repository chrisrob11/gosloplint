package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Why work must not end with the caller's context, for outlives.
const (
	whyReturned = "in a closure that runs after the call returns"
	whyCallback = "in a callback or goroutine that may run after the call returns"
	whyKept     = "in a value the function returns or keeps, which lives past the call"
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
	if keptValue(pass, stack) {
		return whyKept
	}
	for i := len(stack) - 2; i > 0; i-- {
		switch stack[i].(type) {
		case *ast.DeferStmt:
			return whyDeferred
		case *ast.FuncLit:
			if returned(pass, stack, i) {
				return whyReturned
			}
			if handedOn(pass, stack, i) {
				return whyCallback
			}
		case *ast.FuncDecl:
			return ""
		}
	}
	return ""
}

// handedOn reports whether the function literal at stack[i] is handed on
// to run later rather than run in place: an argument of a call, the
// function of a go statement, or assigned to a local the function then
// passes as an argument.
func handedOn(pass *analysis.Pass, stack []ast.Node, i int) bool {
	if i < 1 {
		return false
	}
	lit := stack[i].(ast.Expr)
	switch p := stack[i-1].(type) {
	case *ast.CallExpr:
		if slices.Contains(p.Args, lit) {
			return true
		}
		_, isGo := stack[max(i-2, 0)].(*ast.GoStmt)
		return p.Fun == lit && isGo
	case *ast.AssignStmt:
		return localDoes(pass, stack, i, p, passedOn)
	}
	return false
}

// localDoes reports whether the function around the function literal at
// stack[i] does what does tests with the local the literal is assigned to
// by as: returns it, or passes it on.
func localDoes(pass *analysis.Pass, stack []ast.Node, i int, as *ast.AssignStmt, does func(*analysis.Pass, ast.Node, types.Object) bool) bool {
	for j, r := range as.Rhs {
		if r != stack[i] || j >= len(as.Lhs) {
			continue
		}
		id, ok := as.Lhs[j].(*ast.Ident)
		outer := innermostFunc(stack[:i])
		return ok && outer >= 0 && does(pass, stack[outer], pass.TypesInfo.ObjectOf(id))
	}
	return false
}

// passedOn reports whether fn passes v as an argument of a call.
func passedOn(pass *analysis.Pass, fn ast.Node, v types.Object) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			for _, a := range call.Args {
				if id, ok := ast.Unparen(a).(*ast.Ident); ok && v != nil && pass.TypesInfo.Uses[id] == v {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// keptValue reports whether the call atop stack is an argument of a call
// whose result (an exec.Cmd, a stream, a conn) the function returns or
// stores: the value lives past the call, and so must its context.
func keptValue(pass *analysis.Pass, stack []ast.Node) bool {
	n := len(stack)
	if _, ok := parentCall(stack); !ok || n < 3 {
		return false
	}
	assign, ok := stack[n-3].(*ast.AssignStmt)
	fn := innermostFunc(stack)
	if !ok || fn < 0 || len(assign.Rhs) != 1 {
		return false
	}
	id, ok := assign.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	v := pass.TypesInfo.ObjectOf(id)
	if v == nil || isContextType(v.Type()) {
		return false
	}
	return returnsVar(pass, stack[fn], v) || storedIn(pass, stack[fn], v)
}

// cancelOwned reports whether the call atop stack roots a context whose
// cancel func the function stores (in a field, a map, a struct literal)
// or returns, reached through struct literals and call arguments
// (NewContextWithCause(Context{Context: context.Background()})): the
// holder owns the lifetime, which no one caller's context should end.
func cancelOwned(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	for i := len(stack) - 2; i > fn && fn >= 0; i-- {
		switch x := stack[i].(type) {
		case *ast.CompositeLit, *ast.KeyValueExpr, *ast.UnaryExpr, *ast.ParenExpr, *ast.CallExpr:
			continue
		case *ast.ReturnStmt:
			if len(x.Results) != 1 {
				return false
			}
			tuple, ok := pass.TypesInfo.TypeOf(x.Results[0]).(*types.Tuple)
			return ok && tuple.Len() == 2 && isFunc(tuple.At(1).Type())
		case *ast.AssignStmt:
			if len(x.Lhs) != 2 || len(x.Rhs) != 1 || !isFunc(pass.TypesInfo.TypeOf(x.Lhs[1])) {
				return false
			}
			switch c := x.Lhs[1].(type) {
			case *ast.SelectorExpr, *ast.IndexExpr:
				return true
			case *ast.Ident:
				v := pass.TypesInfo.ObjectOf(c)
				return storedIn(pass, stack[fn], v) || returnsVar(pass, stack[fn], v)
			}
			return false
		default:
			return false
		}
	}
	return false
}

// bridged reports whether the call atop stack roots a WithCancel whose
// cancel the function hands to context.AfterFunc: the caller's ctx is
// already joined for as long as the function wants it (a handshake), and
// the context is detached on purpose after.
func bridged(pass *analysis.Pass, stack []ast.Node) bool {
	n := len(stack)
	fn := innermostFunc(stack)
	if n < 3 || fn < 0 || !lifetimeRoot(pass, stack) {
		return false
	}
	assign, ok := stack[n-3].(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != 2 {
		return false
	}
	id, ok := assign.Lhs[1].(*ast.Ident)
	if !ok {
		return false
	}
	cancel := pass.TypesInfo.ObjectOf(id)
	found := false
	ast.Inspect(stack[fn], func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isContextFunc(pass, call, "AfterFunc") && len(call.Args) == 2 {
			if a, ok := ast.Unparen(call.Args[1]).(*ast.Ident); ok && pass.TypesInfo.Uses[a] == cancel {
				found = true
			}
		}
		return !found
	})
	return found
}

// isFunc reports whether t is a func type, as a cancel func is; a nil t,
// the type of a blank _, is not.
func isFunc(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Signature)
	return ok
}

// returned reports whether the function literal at stack[i] is returned
// by the function around it, directly or through the variable it is
// assigned to.
func returned(pass *analysis.Pass, stack []ast.Node, i int) bool {
	switch p := stack[i-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.AssignStmt:
		return localDoes(pass, stack, i, p, returnsVar)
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
