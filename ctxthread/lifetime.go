package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// Why work must not end with the caller's context, for outlives.
const (
	whyReturned = "in a closure that runs after the call returns"
	whyCallback = "in a callback or goroutine that may run after the call returns"
	whyKept     = "in a value the function returns or keeps, which lives past the call"
	whyDeferred = "in deferred cleanup, which must run even once the work is cancelled"
	whyShutdown = "in a call that shuts down what the context belongs to"
	whyUndo     = "in cleanup, which must run even once the caller's context ends"
	whyFailed   = "on a path taken after a failure, which may be the caller's context ending"
	whyEnded    = "after waiting for a context to end"
	whySelect   = "beside a select that has a case for each of the two contexts, so joining them would make both cases ready at once"
)

// outlives returns why the work at the call atop stack must not end with
// the caller's context, or "": it is handed to a call that stops, exits or
// undoes something, or sits in a deferred call, on the path of a failure,
// after the end of a context, or in a closure the function returns.
// Passing the context itself there cuts the work short;
// context.WithoutCancel keeps its values and drops only that.
func outlives(pass *analysis.Pass, stack []ast.Node) string {
	for _, c := range consumers(pass, stack, map[types.Object]bool{}) {
		call := c[len(c)-1].(*ast.CallExpr)
		switch {
		case stops(call):
			return whyShutdown
		case undoes(calleeName(call)):
			return whyUndo
		}
	}
	if keptValue(pass, stack) {
		return whyKept
	}
	if earlier(stack[max(innermostFunc(stack), 0):], func(s ast.Stmt) bool { return receivesDone(pass, s) }) {
		return whyEnded
	}
	for i := len(stack) - 2; i >= 0; i-- {
		if afterFailure(pass, stack, i) {
			return whyFailed
		}
		if i == 0 {
			break
		}
		switch decl := stack[i].(type) {
		case *ast.DeferStmt:
			return whyDeferred
		case *ast.GoStmt:
			return whyCallback
		case *ast.FuncLit:
			if returned(pass, stack, i) {
				return whyReturned
			}
			if handedOn(pass, stack, i) {
				return whyCallback
			}
		case *ast.FuncDecl:
			if cleanupHelper(decl) {
				return whyUndo
			}
			return ""
		}
	}
	return ""
}

// handedOn reports whether the function literal at stack[i] is handed on
// to run later rather than run in place: an argument of a call, the
// function of a go statement, put in a field, a map or a composite literal,
// or assigned to a local the function then passes as an argument.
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
	case *ast.KeyValueExpr, *ast.CompositeLit:
		return true
	case *ast.AssignStmt:
		if j := slices.Index(p.Rhs, lit); j >= 0 && j < len(p.Lhs) {
			switch p.Lhs[j].(type) {
			case *ast.SelectorExpr, *ast.IndexExpr:
				return true
			}
		}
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
// stores: the value lives past the call, and so must its context. One whose
// Close the function defers ends with the call.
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
	if v == nil || !live(pass, v.Type()) || deferred(pass, stack[fn], v) {
		return false
	}
	return returnsVar(pass, stack[fn], v) || storedIn(pass, stack[fn], v, true)
}

// live reports whether a value of type t can go on using the context it was
// made with: a channel, a func, a type that is closed, stopped or waited
// for, or a pointer or interface another module declares with methods of
// its own (an *http.Client that refreshes a token). Plain data (a parsed
// record) has no use for one.
func live(pass *analysis.Pass, t types.Type) bool {
	if isContextType(t) || isError(t) {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Chan, *types.Signature:
		return true
	}
	ms := types.NewMethodSet(t)
	if _, ok := t.Underlying().(*types.Struct); ok {
		ms = types.NewMethodSet(types.NewPointer(t))
	}
	for _, name := range []string{"Close", "Stop", "Shutdown", "Wait", "Recv", "Release", "Unlock", "Cancel"} {
		if ms.Lookup(nil, name) != nil {
			return true
		}
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	} else if !types.IsInterface(t) {
		return false
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && ms.Len() > 0 && !modrel.Owns(pass, n.Obj().Pkg())
}

// ownership says who ends a context whose cancel func outlives the
// function that makes it.
type ownership int

const (
	// notOwned: the function keeps the cancel func to itself.
	notOwned ownership = iota
	// ownedElsewhere: it returns it, or puts it in a map.
	ownedElsewhere
	// ownedByValue: it stores the cancel func in a field or a struct
	// literal, or hands it with the context to one call that takes both: a
	// value owns the lifetime and ends it, as a grpc.ClientConn does.
	ownedByValue
)

// cancelOwner sorts the context the call atop stack roots by who holds its
// cancel func, reached through struct literals and call arguments
// (NewContextWithCause(Context{Context: context.Background()})): the
// holder owns the lifetime, which no one caller's context should end.
func cancelOwner(pass *analysis.Pass, stack []ast.Node) ownership {
	fn := innermostFunc(stack)
	for i := len(stack) - 2; i > fn && fn >= 0; i-- {
		switch x := stack[i].(type) {
		case *ast.CompositeLit, *ast.KeyValueExpr, *ast.UnaryExpr, *ast.ParenExpr, *ast.CallExpr:
			continue
		case *ast.ReturnStmt:
			if len(x.Results) != 1 {
				return notOwned
			}
			tuple, ok := pass.TypesInfo.TypeOf(x.Results[0]).(*types.Tuple)
			if ok && tuple.Len() == 2 && isFunc(tuple.At(1).Type()) {
				return ownedElsewhere
			}
			return notOwned
		case *ast.AssignStmt:
			if len(x.Lhs) != 2 || len(x.Rhs) != 1 || !isFunc(pass.TypesInfo.TypeOf(x.Lhs[1])) {
				return notOwned
			}
			switch c := x.Lhs[1].(type) {
			case *ast.SelectorExpr:
				return ownedByValue
			case *ast.IndexExpr:
				return ownedElsewhere
			case *ast.Ident:
				return cancelVarOwner(pass, stack[fn], x.Lhs[0], pass.TypesInfo.ObjectOf(c))
			}
			return notOwned
		default:
			return notOwned
		}
	}
	return notOwned
}

// cancelVarOwner sorts cancel, the local holding the cancel func of ctx, by
// what fn does with it.
func cancelVarOwner(pass *analysis.Pass, fn ast.Node, ctx ast.Expr, cancel types.Object) ownership {
	if cancel == nil {
		return notOwned
	}
	out := notOwned
	if storedIn(pass, fn, cancel, true) || returnsVar(pass, fn, cancel) {
		out = ownedElsewhere
	}
	if defersCall(pass, fn, cancel) {
		return out // it ends with the call, so a context in scope can still be its parent
	}
	if id, ok := ctx.(*ast.Ident); ok && storedIn(pass, fn, cancel, false) || ok && passesBoth(pass, fn, pass.TypesInfo.ObjectOf(id), cancel) {
		out = ownedByValue
	}
	return out
}

// defersCall reports whether fn has the statement defer cancel(): the
// context ends with the call. A deferred function that cancels only after an
// error leaves it to its owner.
func defersCall(pass *analysis.Pass, fn ast.Node, cancel types.Object) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok && lit != fn {
			return false // a goroutine that defers it outlives the call
		}
		if d, ok := n.(*ast.DeferStmt); ok {
			id, ok := ast.Unparen(d.Call.Fun).(*ast.Ident)
			found = found || ok && pass.TypesInfo.Uses[id] == cancel
		}
		return !found
	})
	return found
}

// passesBoth reports whether one call in fn takes both ctx and cancel, as
// arguments of their own.
func passesBoth(pass *analysis.Pass, fn ast.Node, ctx, cancel types.Object) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !isContextFunc(pass, call, "AfterFunc") {
			has := func(v types.Object) bool {
				return slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
					id, ok := ast.Unparen(a).(*ast.Ident)
					return ok && v != nil && pass.TypesInfo.Uses[id] == v
				})
			}
			found = found || has(ctx) && has(cancel)
		}
		return !found
	})
	return found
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
	case len(call.Args) > 0 && isContextFunc(pass, call, derivers...):
		return rootOf(pass, call.Args[0])
	case isContextType(pass.TypesInfo.TypeOf(call)):
		// A function of the code's own that adds to a context it is given
		// (s.via(context.Background())).
		for _, a := range call.Args {
			if root := rootOf(pass, a); root != "" {
				return root
			}
		}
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
			if len(x.Values) == 0 {
				return true // var ctx context.Context holds nothing yet
			}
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
// a field or, given elems, a map or slice element.
func storedIn(pass *analysis.Pass, fn ast.Node, v types.Object, elems bool) bool {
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
				case *ast.SelectorExpr:
					found = found || is(r)
				case *ast.IndexExpr:
					found = found || elems && is(r)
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
				if visibleVar(pass, call.Pos(), nil, has) != nil {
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
