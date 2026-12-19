package ctxthread

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// derivers are the functions of package context that make a context from
// the one they are given.
var derivers = []string{
	"WithCancel", "WithCancelCause", "WithTimeout", "WithTimeoutCause", "WithDeadline", "WithDeadlineCause",
	"WithValue", "WithoutCancel",
}

// consumers returns, for each call that is handed the context atop stack,
// the nodes enclosing that call, outermost first and ending with it. The
// context is followed through package context's With functions and the
// locals it is assigned to, inside the innermost function of stack.
func consumers(pass *analysis.Pass, stack []ast.Node, seen map[types.Object]bool) [][]ast.Node {
	for {
		parent, ok := parentCall(stack)
		if !ok {
			break
		}
		stack = stack[:len(stack)-1]
		if !isContextFunc(pass, parent, derivers...) {
			return [][]ast.Node{stack}
		}
	}
	v := assignedTo(pass, stack)
	fn := innermostFunc(stack)
	if v == nil || seen[v] || fn < 0 {
		return nil
	}
	seen[v] = true
	var out [][]ast.Node
	after := stack[len(stack)-1].End()
	at := slices.Clone(stack[:fn])
	ast.Inspect(stack[fn], func(n ast.Node) bool {
		if n == nil {
			at = at[:len(at)-1]
			return false
		}
		at = append(at, n)
		if id, ok := n.(*ast.Ident); ok && id.Pos() > after && pass.TypesInfo.Uses[id] == v {
			if _, ok := parentCall(at); ok {
				out = append(out, consumers(pass, slices.Clone(at), seen)...)
			}
		}
		return true
	})
	return out
}

// assignedTo returns the local the expression atop stack is the value of,
// the first one when it is a call with several results, or nil.
func assignedTo(pass *analysis.Pass, stack []ast.Node) types.Object {
	if len(stack) < 2 {
		return nil
	}
	var id *ast.Ident
	switch s := stack[len(stack)-2].(type) {
	case *ast.AssignStmt:
		if i := slices.Index(s.Rhs, stack[len(stack)-1].(ast.Expr)); i >= 0 {
			id, _ = s.Lhs[i].(*ast.Ident)
		}
	case *ast.ValueSpec:
		if i := slices.Index(s.Values, stack[len(stack)-1].(ast.Expr)); i >= 0 {
			id = s.Names[i]
		}
	}
	if id == nil {
		return nil
	}
	return pass.TypesInfo.ObjectOf(id)
}

// propagated reports whether every call handed the context atop stack
// returns an error the function around it returns: a cancelled call then
// reaches the caller as its error, so the caller's own context is safe to
// pass.
func propagated(pass *analysis.Pass, stack []ast.Node) bool {
	calls := consumers(pass, stack, map[types.Object]bool{})
	return len(calls) > 0 && !slices.ContainsFunc(calls, func(c []ast.Node) bool { return !errorReturned(pass, c) })
}

// errorReturned reports whether the function around the call atop stack
// returns the call's error: in a return statement, after err != nil, or in a
// field of a local it returns (r.Err = cmd.Run()).
func errorReturned(pass *analysis.Pass, stack []ast.Node) bool {
	if !yieldsError(pass, stack[len(stack)-1].(*ast.CallExpr)) {
		return laterReturned(pass, stack)
	}
	n := len(stack)
	if n < 3 {
		return false
	}
	switch p := stack[n-2].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.AssignStmt:
		if len(p.Rhs) != 1 {
			return false
		}
		switch l := p.Lhs[len(p.Lhs)-1].(type) {
		case *ast.Ident:
			return l.Name != "_" && returnsAfter(pass, stack[n-3], p, pass.TypesInfo.ObjectOf(l))
		case *ast.SelectorExpr:
			id, ok := l.X.(*ast.Ident)
			fn := innermostFunc(stack)
			return ok && fn >= 0 && returnsVar(pass, stack[fn], pass.TypesInfo.ObjectOf(id))
		}
	}
	return false
}

// laterReturned reports whether the error of the call atop stack comes from
// what it returns, as a *sql.Row's does from Scan and an *exec.Cmd's from
// Run, and the function returns it: in a call chained to it, or in each
// call of a method of the local it is assigned to, Close aside.
func laterReturned(pass *analysis.Pass, stack []ast.Node) bool {
	n := len(stack)
	if n >= 3 {
		sel, ok := stack[n-2].(*ast.SelectorExpr)
		outer, isCall := stack[n-3].(*ast.CallExpr)
		if ok && isCall && outer.Fun == ast.Expr(sel) {
			return errorReturned(pass, stack[:n-2])
		}
	}
	v := assignedTo(pass, stack)
	fn := innermostFunc(stack)
	if v == nil || fn < 0 {
		return false
	}
	returned, lost := 0, 0
	at := slices.Clone(stack[:fn])
	ast.Inspect(stack[fn], func(n ast.Node) bool {
		if n == nil {
			at = at[:len(at)-1]
			return false
		}
		at = append(at, n)
		call, ok := n.(*ast.CallExpr)
		if !ok || !yieldsError(pass, call) || calleeName(call) == "Close" {
			return true
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || !mentions(pass, sel.X, v) {
			return true
		}
		if errorReturned(pass, at) {
			returned++
		} else {
			lost++
		}
		return true
	})
	return returned > 0 && lost == 0
}

// returnsError reports whether the function around the node atop stack has
// an error for its last result.
func returnsError(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	if fn < 0 {
		return false
	}
	res := funcType(stack[fn]).Results
	return res != nil && isError(pass.TypesInfo.TypeOf(res.List[len(res.List)-1].Type))
}

// yieldsError reports whether the last result of call is an error.
func yieldsError(pass *analysis.Pass, call *ast.CallExpr) bool {
	t := pass.TypesInfo.TypeOf(call)
	if tuple, ok := t.(*types.Tuple); ok {
		if tuple.Len() == 0 {
			return false
		}
		t = tuple.At(tuple.Len() - 1).Type()
	}
	return isError(t)
}

func isError(t types.Type) bool {
	return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
}

// returnsAfter reports whether err, which assign sets, is returned by the
// if statement assign opens, or by the next statement of its block, past an
// if that only logs it.
func returnsAfter(pass *analysis.Pass, around ast.Node, assign *ast.AssignStmt, err types.Object) bool {
	next := around
	if block, ok := around.(*ast.BlockStmt); ok {
		i := slices.Index(block.List, ast.Stmt(assign)) + 1
		if i > 0 && i+1 < len(block.List) && logsOnly(pass, block.List[i], err) {
			i++
		}
		if i == 0 || i == len(block.List) {
			return false
		}
		next = block.List[i]
	}
	if ifs, ok := next.(*ast.IfStmt); ok {
		if !mentions(pass, ifs.Cond, err) {
			return false
		}
		next = ifs.Body
	}
	found := false
	ast.Inspect(next, func(n ast.Node) bool {
		if ret, ok := n.(*ast.ReturnStmt); ok {
			v, isVar := err.(*types.Var) // a bare return hands back a named result
			found = found || len(ret.Results) == 0 && isVar && v.Kind() == types.ResultVar ||
				slices.ContainsFunc(ret.Results, func(r ast.Expr) bool { return mentions(pass, r, err) })
		}
		_, lit := n.(*ast.FuncLit)
		return !found && !lit
	})
	return found
}

// logsOnly reports whether s is an if testing err that neither leaves nor
// sets err: what comes after it still sees err.
func logsOnly(pass *analysis.Pass, s ast.Stmt, err types.Object) bool {
	ifs, ok := s.(*ast.IfStmt)
	if !ok || ifs.Else != nil || !mentions(pass, ifs.Cond, err) {
		return false
	}
	only := true
	ast.Inspect(ifs.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt, *ast.BranchStmt:
			only = false
		case *ast.AssignStmt:
			only = only && !slices.ContainsFunc(x.Lhs, func(l ast.Expr) bool { return mentions(pass, l, err) })
		}
		return only
	})
	return only
}

// mentions reports whether n uses v.
func mentions(pass *analysis.Pass, n ast.Node, v types.Object) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && v != nil && pass.TypesInfo.Uses[id] == v {
			found = true
		}
		return !found
	})
	return found
}

// blockingLock reports whether the context atop stack only goes to calls
// that take a lock (Lock, Acquire) and whose error is dropped in a function
// that returns none: the call must wait for the lock, as a cancelled
// context would let the code after it run without one.
// semaphore.Weighted's docs ask for context.Background there.
func blockingLock(pass *analysis.Pass, stack []ast.Node) bool {
	calls := consumers(pass, stack, map[types.Object]bool{})
	return len(calls) > 0 && !slices.ContainsFunc(calls, func(c []ast.Node) bool {
		call := c[len(c)-1].(*ast.CallExpr)
		name := strings.ToLower(calleeName(call))
		if !slices.ContainsFunc([]string{"lock", "rlock", "acquire"}, func(p string) bool { return strings.HasPrefix(name, p) }) {
			return true
		}
		return !reportsFailure(pass, call) || !dropped(c)
	})
}

// reportsFailure reports whether the last result of call is an error or a
// bool, which tells whether a lock was taken.
func reportsFailure(pass *analysis.Pass, call *ast.CallExpr) bool {
	b, ok := pass.TypesInfo.TypeOf(call).(*types.Basic)
	return ok && b.Info()&types.IsBoolean != 0 || yieldsError(pass, call)
}

// dropped reports whether the results of the call atop stack are unused: a
// statement of its own, or assigned to _.
func dropped(stack []ast.Node) bool {
	switch p := stack[len(stack)-2].(type) {
	case *ast.ExprStmt:
		return true
	case *ast.AssignStmt:
		id, ok := p.Lhs[len(p.Lhs)-1].(*ast.Ident)
		return ok && id.Name == "_"
	}
	return false
}

// calleeName is the name call calls its function by, or "".
func calleeName(call *ast.CallExpr) string {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name
	case *ast.Ident:
		return f.Name
	}
	return ""
}

// bounded reports whether the context atop stack ends by itself: it is
// given a timeout or a deadline, or goes to a call whose cancel func the
// function defers (ctx, cancel := caddy.NewContext(...); defer cancel()).
func bounded(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	for i := len(stack) - 2; i > fn; i-- {
		switch x := stack[i].(type) {
		case *ast.CallExpr:
			if timed(pass, x) {
				return true
			}
		case *ast.AssignStmt:
			if len(x.Lhs) != 2 || len(x.Rhs) != 1 {
				return false
			}
			id, ok := x.Lhs[1].(*ast.Ident)
			return ok && isFunc(pass.TypesInfo.TypeOf(id)) && deferred(pass, stack[fn], pass.TypesInfo.ObjectOf(id))
		case ast.Stmt:
			return false
		}
	}
	return false
}

// timed reports whether call is context.WithTimeout, WithDeadline or one of
// their Cause variants.
func timed(pass *analysis.Pass, call *ast.CallExpr) bool {
	return isContextFunc(pass, call, "WithTimeout", "WithDeadline", "WithTimeoutCause", "WithDeadlineCause")
}

// deferred reports whether fn defers a call of v, or of a method of v that
// closes it, directly or in a deferred function literal.
func deferred(pass *analysis.Pass, fn ast.Node, v types.Object) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		d, ok := n.(*ast.DeferStmt)
		if !ok {
			return !found
		}
		ast.Inspect(d, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return !found
			}
			switch f := ast.Unparen(call.Fun).(type) {
			case *ast.Ident:
				found = found || v != nil && pass.TypesInfo.Uses[f] == v
			case *ast.SelectorExpr:
				found = found || stops(call) && mentions(pass, f.X, v)
			}
			return !found
		})
		return !found
	})
	return found
}

// ended reports whether v, a context in scope at pos, is already done
// there: its cancel func was called, not deferred, earlier in a block pos
// is in (ctx, cancel := ...; cancel(); wait(context.Background())).
func ended(pass *analysis.Pass, stack []ast.Node, v *types.Var) bool {
	outer := outermostFunc(stack)
	if outer < 0 {
		return false
	}
	var cancel types.Object
	ast.Inspect(stack[outer], func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if ok && len(as.Lhs) == 2 && len(as.Rhs) == 1 && as.End() < stack[len(stack)-1].Pos() {
			ctx, ok1 := as.Lhs[0].(*ast.Ident)
			c, ok2 := as.Lhs[1].(*ast.Ident)
			if ok1 && ok2 && pass.TypesInfo.ObjectOf(ctx) == v && isFunc(pass.TypesInfo.TypeOf(c)) {
				cancel = pass.TypesInfo.ObjectOf(c)
			}
		}
		return true
	})
	if cancel == nil {
		return false
	}
	return earlier(stack[outer:], func(s ast.Stmt) bool {
		es, ok := s.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := ast.Unparen(call.Fun).(*ast.Ident)
		return ok && pass.TypesInfo.Uses[id] == cancel
	})
}

// earlier reports whether is holds for a statement that has already run
// when the node atop stack does: one before it in a block enclosing it.
func earlier(stack []ast.Node, is func(ast.Stmt) bool) bool {
	pos := stack[len(stack)-1].Pos()
	for _, n := range stack {
		var list []ast.Stmt
		switch b := n.(type) {
		case *ast.BlockStmt:
			list = b.List
		case *ast.CaseClause:
			list = b.Body
		case *ast.CommClause:
			list = b.Body
		}
		if slices.ContainsFunc(list, func(s ast.Stmt) bool { return s.End() < pos && is(s) }) {
			return true
		}
	}
	return false
}

// unset reports whether v is declared with no value (var ctx
// context.Context) and nothing before the call atop stack assigns it: it
// still holds nil there.
func unset(pass *analysis.Pass, stack []ast.Node, v *types.Var) bool {
	outer := outermostFunc(stack)
	if outer < 0 {
		return false
	}
	bare, set := false, false
	pos := stack[len(stack)-1].Pos()
	ast.Inspect(stack[outer], func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			for _, id := range x.Names {
				bare = bare || len(x.Values) == 0 && pass.TypesInfo.Defs[id] == v
			}
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				id, ok := l.(*ast.Ident)
				set = set || ok && x.End() < pos && pass.TypesInfo.ObjectOf(id) == v
			}
		}
		return true
	})
	return bare && !set
}

// sleepingLoop reports whether the call atop stack sits in a loop of its
// function that pauses with time.Sleep between passes.
func sleepingLoop(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	for i := len(stack) - 1; i > fn; i-- {
		switch stack[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt:
		default:
			continue
		}
		found := false
		ast.Inspect(stack[i], func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
				found = found || ok && f.Pkg() != nil && f.Pkg().Path() == "time" && f.Name() == "Sleep"
			}
			_, lit := n.(*ast.FuncLit)
			return !found && !lit
		})
		if found {
			return true
		}
	}
	return false
}

// afterFailure reports whether the statement atop stack[:i+2] runs because
// something failed or a context ended: stack[i] is an if testing err !=
// nil (or errors.Is) whose body holds it, or a select case receiving from
// a Done channel.
func afterFailure(pass *analysis.Pass, stack []ast.Node, i int) bool {
	switch x := stack[i].(type) {
	case *ast.IfStmt:
		return stack[i+1] == x.Body && testsError(pass, x.Cond)
	case *ast.CommClause:
		return stack[i+1] != x.Comm && x.Comm != nil && receivesDone(pass, x.Comm)
	}
	return false
}

// testsError reports whether cond holds only when something failed: err !=
// nil, or errors.Is, alone or in a chain.
func testsError(pass *analysis.Pass, cond ast.Expr) bool {
	switch x := ast.Unparen(cond).(type) {
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			return testsError(pass, x.X) || testsError(pass, x.Y)
		}
		return x.Op == token.NEQ && (isError(pass.TypesInfo.TypeOf(x.X)) && pass.TypesInfo.Types[x.Y].IsNil())
	case *ast.CallExpr:
		f, ok := typeutil.Callee(pass.TypesInfo, x).(*types.Func)
		return ok && f.Pkg() != nil && f.Pkg().Path() == "errors" && f.Name() == "Is"
	}
	return false
}

// receivesDone reports whether s waits for a context to end: <-ctx.Done().
func receivesDone(pass *analysis.Pass, s ast.Stmt) bool {
	var e ast.Expr
	switch x := s.(type) {
	case *ast.ExprStmt:
		e = x.X
	case *ast.AssignStmt:
		e = x.Rhs[0]
	}
	recv, ok := ast.Unparen(e).(*ast.UnaryExpr)
	if !ok || recv.Op != token.ARROW {
		return false
	}
	call, ok := ast.Unparen(recv.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == "context" && f.Name() == "Done"
}
