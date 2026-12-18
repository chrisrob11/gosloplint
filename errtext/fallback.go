package errtext

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"
)

// fallbacks is the error texts of f matched as a fallback to errors.Is or
// errors.As on the same error, for a producer that does not wrap: in one
// || chain with it (or one && chain with its negation), or in the
// statement after an if on it that returns, when that statement gives the
// same answer.
func (c checker) fallbacks(f *ast.File) map[ast.Expr]bool {
	out := map[ast.Expr]bool{}
	mark := func(n ast.Node, errs map[string]bool) {
		ast.Inspect(n, func(x ast.Node) bool {
			if e, ok := x.(ast.Expr); ok {
				if call := c.text(e); call != nil && errs[source(call)] {
					out[e] = true
				}
			}
			return true
		})
	}
	afterGuards := func(list []ast.Stmt) {
		var errs map[string]bool
		var ret *ast.ReturnStmt
		for _, s := range list {
			if errs != nil && c.sameAnswer(ret, s) {
				mark(s, errs)
			}
			if g, r := c.guard(s); g != nil {
				errs, ret = g, r
			} else if !c.textDef(s) {
				errs = nil
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op != token.LOR && n.Op != token.LAND {
				break
			}
			ops := chain(n, n.Op)
			errs := map[string]bool{}
			for _, o := range ops {
				if src := c.identity(o, n.Op == token.LAND); src != "" {
					errs[src] = true
				}
			}
			if len(errs) > 0 {
				for _, o := range ops {
					mark(o, errs)
				}
			}
		case *ast.BlockStmt:
			afterGuards(n.List)
		case *ast.CaseClause:
			afterGuards(n.Body)
		case *ast.CommClause:
			afterGuards(n.Body)
		}
		return true
	})
	return out
}

// chain is the operands of e joined by op, flattened.
func chain(e ast.Expr, op token.Token) []ast.Expr {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == op {
		return append(chain(b.X, op), chain(b.Y, op)...)
	}
	return []ast.Expr{e}
}

// identity is the error e matches with errors.Is or errors.As, negated
// when not is set, as source text; "" when e is no such call.
func (c checker) identity(e ast.Expr, not bool) string {
	e = ast.Unparen(e)
	if not {
		u, ok := e.(*ast.UnaryExpr)
		if !ok || u.Op != token.NOT {
			return ""
		}
		e = ast.Unparen(u.X)
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return ""
	}
	fn, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "errors" || fn.Name() != "Is" && fn.Name() != "As" {
		return ""
	}
	return types.ExprString(ast.Unparen(call.Args[0]))
}

// guard is the errors s's condition matches with errors.Is or errors.As,
// when s is an if with no else whose body returns, and that return; nil
// otherwise.
func (c checker) guard(s ast.Stmt) (map[string]bool, *ast.ReturnStmt) {
	is, ok := s.(*ast.IfStmt)
	if !ok || is.Else != nil {
		return nil, nil
	}
	ret := lastReturn(is.Body)
	if ret == nil {
		return nil, nil
	}
	errs := map[string]bool{}
	for _, o := range chain(is.Cond, token.LOR) {
		if src := c.identity(o, false); src != "" {
			errs[src] = true
		}
	}
	if len(errs) == 0 {
		return nil, nil
	}
	return errs, ret
}

// sameAnswer reports whether s answers what guard return ret answers: it
// returns one bool where ret does, as a predicate's second way to say
// yes, or it is an if whose body returns what ret returns.
func (c checker) sameAnswer(ret *ast.ReturnStmt, s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		if len(ret.Results) != 1 || len(s.Results) != 1 {
			return false
		}
		b, ok := c.pass.TypesInfo.TypeOf(ret.Results[0]).Underlying().(*types.Basic)
		return ok && b.Info()&types.IsBoolean != 0
	case *ast.IfStmt:
		r := lastReturn(s.Body)
		if r == nil || len(r.Results) != len(ret.Results) {
			return false
		}
		for i, e := range r.Results {
			if types.ExprString(e) != types.ExprString(ret.Results[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// lastReturn is the return that ends b, or nil.
func lastReturn(b *ast.BlockStmt) *ast.ReturnStmt {
	if len(b.List) == 0 {
		return nil
	}
	r, _ := b.List[len(b.List)-1].(*ast.ReturnStmt)
	return r
}

// textDef reports whether s only defines a local holding an error's text,
// msg := err.Error().
func (c checker) textDef(s ast.Stmt) bool {
	as, ok := s.(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 {
		return false
	}
	call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	return ok && errorCall(c.pass.TypesInfo, call)
}

// source is the error whose Error method call calls, as source text.
func source(call *ast.CallExpr) string {
	return types.ExprString(ast.Unparen(call.Fun.(*ast.SelectorExpr).X))
}

// classifier reports whether fd is a small named predicate on an error,
// func isConnRefused(err error) bool: an error parameter, one bool result,
// and at most four statements, the last a return and the others
// declarations or ifs that return. The match inside one is the fix for a
// text no sentinel carries, not a finding.
func classifier(info *types.Info, fd *ast.FuncDecl) bool {
	if fd.Body == nil || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || len(fd.Type.Results.List[0].Names) > 1 {
		return false
	}
	if !types.Identical(info.TypeOf(fd.Type.Results.List[0].Type), types.Typ[types.Bool]) {
		return false
	}
	hasErr := false
	for _, p := range fd.Type.Params.List {
		hasErr = hasErr || types.Identical(info.TypeOf(p.Type), types.Universe.Lookup("error").Type())
	}
	body := fd.Body.List
	if !hasErr || len(body) == 0 || len(body) > 4 {
		return false
	}
	if _, ok := body[len(body)-1].(*ast.ReturnStmt); !ok {
		return false
	}
	for _, s := range body[:len(body)-1] {
		switch s := s.(type) {
		case *ast.DeclStmt:
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				return false
			}
		case *ast.IfStmt:
			if s.Else != nil || len(s.Body.List) == 0 {
				return false
			}
			if _, ok := s.Body.List[len(s.Body.List)-1].(*ast.ReturnStmt); !ok {
				return false
			}
		default:
			return false
		}
	}
	return true
}
