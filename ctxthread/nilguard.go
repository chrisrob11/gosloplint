package ctxthread

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// nilGuarded returns the context the call atop stack stands in for when it
// is nil: the call sits in the body of `if x == nil`, in the else of
// `if x != nil`, or sets a default that the next statement,
// `if x != nil { v = ... }`, replaces. Passing x there would pass nil.
func nilGuarded(pass *analysis.Pass, stack []ast.Node, ctxType types.Type) (ast.Expr, bool) {
	fn := innermostFunc(stack)
	for i := len(stack) - 2; i > fn; i-- {
		ifs, ok := stack[i].(*ast.IfStmt)
		if !ok {
			continue
		}
		if x, ok := nilTest(pass, ifs.Cond, token.EQL, ctxType); ok && stack[i+1] == ifs.Body {
			return x, true
		}
		if x, ok := nilTest(pass, ifs.Cond, token.NEQ, ctxType); ok && ifs.Else != nil && stack[i+1] == ifs.Else {
			return x, true
		}
	}
	return defaultReplaced(pass, stack, ctxType)
}

// defaultContext reports whether the call is the default of a function that
// returns a context it keeps or derives (if d.rootCtx != nil { return
// d.rootCtx }; return context.Background()): the type's own unset state. A
// ctx parameter would be no fix, as the function is there to supply one.
// Where the other context it returns is its parameter, x is that one.
func (m *maker) defaultContext(ctxType types.Type) (x string, ok bool) {
	if len(m.stack) < 2 || !m.handsOn() {
		return "", false
	}
	if _, isRet := m.stack[len(m.stack)-2].(*ast.ReturnStmt); !isRet {
		return "", false
	}
	fn := m.stack[innermostFunc(m.stack)]
	tested := map[string]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return n == fn
		case *ast.IfStmt:
			for _, op := range []token.Token{token.EQL, token.NEQ} {
				if e, is := nilTest(m.pass, n.Cond, op, ctxType); is {
					tested[types.ExprString(e)] = true
				}
			}
		case *ast.ReturnStmt:
			for _, r := range n.Results {
				if r = ast.Unparen(r); r == ast.Expr(m.call) || !implements(m.pass.TypesInfo.TypeOf(r), ctxType) || m.pass.TypesInfo.Types[r].IsNil() {
					continue
				}
				if isParam(m.pass, m.stack, r) {
					x = types.ExprString(r)
				} else if call, isCall := r.(*ast.CallExpr); !isCall || !m.makesOne(call) {
					ok = true
				}
			}
		}
		return true
	})
	if ok || !tested[x] {
		x = ""
	}
	return x, ok
}

// makesOne reports whether call is context.Background or context.TODO.
func (m *maker) makesOne(call *ast.CallExpr) bool {
	fn, ok := typeutil.Callee(m.pass.TypesInfo, call).(*types.Func)
	return ok && (fn.FullName() == "context.Background" || fn.FullName() == "context.TODO")
}

// holderGuarded reports whether the call atop stack stands in where what
// holds the context, a *cobra.Command or an *http.Request, is nil: in the
// body of if cmd == nil, or a default the next statement replaces (if cmd
// != nil { ctx = cmd.Context() }). The code already uses the context where
// there is one, and cmd.Context() would panic where there is none.
func holderGuarded(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	for i := len(stack) - 2; i > fn && i > 0; i-- {
		ifs, ok := stack[i].(*ast.IfStmt)
		if ok && (stack[i+1] == ifs.Body && testsHolder(pass, ifs.Cond, token.EQL) ||
			ifs.Else != nil && stack[i+1] == ifs.Else && testsHolder(pass, ifs.Cond, token.NEQ)) {
			return true
		}
	}
	name, next := replacedNext(stack)
	return next != nil && testsHolder(pass, next.Cond, token.NEQ) && assigns(next.Body, name)
}

// testsHolder reports whether cond compares a command or a request with
// nil by op.
func testsHolder(pass *analysis.Pass, cond ast.Expr, op token.Token) bool {
	found := false
	ast.Inspect(cond, func(n ast.Node) bool {
		if bin, ok := n.(*ast.BinaryExpr); ok && bin.Op == op && pass.TypesInfo.Types[bin.Y].IsNil() {
			t := pass.TypesInfo.TypeOf(bin.X)
			found = found || isCobraCommand(t) || isRequest(t)
		}
		return !found
	})
	return found
}

// nilTest returns x when cond is `x op nil` or `nil op x` and x is a
// context, or, for ==, a && chain holding one (for !=, a || chain): the
// branch where cond holds (or fails, for !=) has x nil.
func nilTest(pass *analysis.Pass, cond ast.Expr, op token.Token, ctxType types.Type) (ast.Expr, bool) {
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok {
		return nil, false
	}
	if op == token.EQL && bin.Op == token.LAND || op == token.NEQ && bin.Op == token.LOR {
		if x, ok := nilTest(pass, bin.X, op, ctxType); ok {
			return x, true
		}
		return nilTest(pass, bin.Y, op, ctxType)
	}
	if bin.Op != op {
		return nil, false
	}
	for _, pair := range [][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		if pass.TypesInfo.Types[pair[1]].IsNil() && implements(pass.TypesInfo.TypeOf(pair[0]), ctxType) {
			return pair[0], true
		}
	}
	return nil, false
}

// defaultReplaced returns x when the call atop stack is the whole value of
// `v := ...` (or `v = ...`) and the next statement is
// `if x != nil { v = ... }`: the call is what v holds when x is nil.
func defaultReplaced(pass *analysis.Pass, stack []ast.Node, ctxType types.Type) (ast.Expr, bool) {
	name, next := replacedNext(stack)
	if next == nil {
		return nil, false
	}
	x, ok := nilTest(pass, next.Cond, token.NEQ, ctxType)
	if !ok || !assigns(next.Body, name) {
		return nil, false
	}
	return x, true
}

// replacedNext returns the variable the call atop stack is the whole value
// of, as written, and the if statement right after that assignment, or nil.
func replacedNext(stack []ast.Node) (string, *ast.IfStmt) {
	n := len(stack)
	if n < 3 {
		return "", nil
	}
	assign, ok := stack[n-2].(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return "", nil
	}
	block, ok := stack[n-3].(*ast.BlockStmt)
	if !ok {
		return "", nil
	}
	i := slices.Index(block.List, ast.Stmt(assign))
	if i < 0 || i+1 >= len(block.List) {
		return "", nil
	}
	ifs, _ := block.List[i+1].(*ast.IfStmt)
	return types.ExprString(assign.Lhs[0]), ifs
}

// assigns reports whether body assigns to the variable written as name.
func assigns(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			found = found || slices.ContainsFunc(as.Lhs, func(l ast.Expr) bool { return types.ExprString(l) == name })
		}
		return !found
	})
	return found
}

// optionalContext reports whether x, the context a fallback replaces when
// nil, is nil by design rather than by a caller's mistake: a field of an
// options or config struct, left unset for the default, or a context
// another module's API hands out nil (logrus's Entry.Context, cobra's
// Command.Context() before Execute). The fallback is then the code's only
// safe choice. A local is judged by the value it is declared with.
func optionalContext(pass *analysis.Pass, stack []ast.Node, x ast.Expr) bool {
	x = ast.Unparen(x)
	if id, ok := x.(*ast.Ident); ok {
		if def := definition(pass, stack, pass.TypesInfo.Uses[id]); def != nil {
			x = ast.Unparen(def)
		}
	}
	switch e := x.(type) {
	case *ast.SelectorExpr:
		sel := pass.TypesInfo.Selections[e]
		if sel == nil || sel.Kind() != types.FieldVal {
			return false
		}
		t := types.Unalias(sel.Recv())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		n, ok := t.(*types.Named)
		return ok && (!modrel.Owns(pass, n.Obj().Pkg()) || optionsName(n.Obj().Name()))
	case *ast.CallExpr:
		fn, ok := typeutil.Callee(pass.TypesInfo, e).(*types.Func)
		return ok && fn.Pkg() != nil && !modrel.Owns(pass, fn.Pkg())
	}
	return false
}

// optionsName reports whether a type's name says it holds options or
// configuration, whose unset fields take defaults.
func optionsName(name string) bool {
	l := strings.ToLower(name)
	for _, s := range []string{"options", "opts", "option", "config", "cfg", "conf", "settings", "params"} {
		if strings.HasSuffix(l, s) {
			return true
		}
	}
	return false
}

// definition returns the value v is declared with, `v := value` or
// `var v = value`, in the outermost function of stack, or nil.
func definition(pass *analysis.Pass, stack []ast.Node, v types.Object) ast.Expr {
	outer := outermostFunc(stack)
	if outer < 0 || v == nil {
		return nil
	}
	var out ast.Expr
	ast.Inspect(stack[outer], func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if id, ok := l.(*ast.Ident); ok && x.Tok == token.DEFINE && pass.TypesInfo.Defs[id] == v {
					out = valueFor(len(x.Lhs), x.Rhs, i)
				}
			}
		case *ast.ValueSpec:
			for i, id := range x.Names {
				if pass.TypesInfo.Defs[id] == v {
					out = valueFor(len(x.Names), x.Values, i)
				}
			}
		}
		return out == nil
	})
	return out
}

// valueFor returns the value the i-th of n names on the left is assigned
// from values: its own, or the one multi-value call all share.
func valueFor(n int, values []ast.Expr, i int) ast.Expr {
	switch len(values) {
	case n:
		return values[i]
	case 1:
		return values[0]
	}
	return nil
}
