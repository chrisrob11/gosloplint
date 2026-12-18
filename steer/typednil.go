package steer

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

const msgTypedNil = "%s returns %s as %s, but %s is a %s declared with no value: on a path that leaves it nil, " +
	"the caller's != nil check is true, for a non-nil interface holding a nil %s. " +
	"Return nil explicitly on that path, or declare %s as %s"

// typedNil reports a return statement handing a local variable declared
// without a value (var e *MyErr) to an interface result, when no statement
// on every path to it sets the variable: where it is still nil, the
// interface is not. The variable is a pointer, or for an error result any
// nilable type (type Errors []error). Left alone: a return inside an if
// testing the variable against nil, and a variable whose address is taken
// anywhere (errors.As(err, &e) sets it).
func (c *checker) typedNil(ft *ast.FuncType, stack []ast.Node) {
	var body *ast.BlockStmt
	switch p := stack[len(stack)-2].(type) {
	case *ast.FuncDecl:
		body = p.Body
	case *ast.FuncLit:
		body = p.Body
	}
	if ft.Results == nil || body == nil || !c.s.enabled(TypedNil) {
		return
	}
	var results []types.Type
	for _, field := range ft.Results.List {
		for range max(1, len(field.Names)) {
			results = append(results, c.pass.TypesInfo.TypeOf(field.Type))
		}
	}
	unset := c.declaredUnset(body)
	if len(unset) == 0 {
		return
	}
	site := label(stack)
	var path []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			path = path[:len(path)-1]
			return false
		}
		path = append(path, n)
		switch n := n.(type) {
		case *ast.FuncLit:
			path = path[:len(path)-1]
			return false
		case *ast.ReturnStmt:
			if len(n.Results) != len(results) {
				break
			}
			for i, r := range n.Results {
				v := c.unsetVar(r, unset)
				if v == nil || !types.IsInterface(results[i]) || c.nilTested(path, v) || c.setBefore(path, v) {
					continue
				}
				if _, ptr := v.Type().Underlying().(*types.Pointer); ptr || types.Implements(results[i], errorType) {
					c.reportTypedNil(site, r, v, results[i])
				}
			}
		}
		return true
	})
}

// setBefore reports whether a statement before the last node of path, in
// a block holding it, sets v on every path through it.
func (c *checker) setBefore(path []ast.Node, v *types.Var) bool {
	for i, n := range path[:len(path)-1] {
		var list []ast.Stmt
		switch b := n.(type) {
		case *ast.BlockStmt:
			list = b.List
		case *ast.CaseClause:
			list = b.Body
		case *ast.CommClause:
			list = b.Body
		}
		for _, s := range list {
			if s == path[i+1] {
				break
			}
			if c.sets(s, v) {
				return true
			}
		}
	}
	return false
}

// sets reports whether s sets v on every path through it: an assignment to
// it; an if setting it in both branches, or in its body when its condition
// is v == nil; a block, a for with no condition, or a switch with a
// default whose every clause sets it.
func (c *checker) sets(s ast.Stmt, v *types.Var) bool {
	switch s := s.(type) {
	case *ast.AssignStmt:
		return slices.ContainsFunc(s.Lhs, func(e ast.Expr) bool { return c.isVar(e, v) })
	case *ast.BlockStmt:
		return slices.ContainsFunc(s.List, func(s ast.Stmt) bool { return c.sets(s, v) })
	case *ast.IfStmt:
		b, ok := ast.Unparen(s.Cond).(*ast.BinaryExpr)
		if ok && b.Op == token.EQL && c.isVarNil(b.X, b.Y, v) && (c.sets(s.Body, v) || leaves(s.Body.List)) {
			return true
		}
		return s.Else != nil && c.sets(s.Body, v) && c.sets(s.Else, v)
	case *ast.ForStmt:
		return s.Cond == nil && c.sets(s.Body, v)
	case *ast.SwitchStmt:
		return c.clausesSet(s.Body, v)
	case *ast.TypeSwitchStmt:
		return c.clausesSet(s.Body, v)
	}
	return false
}

// leaves reports whether list ends in a return, a break, continue or goto,
// or a call of panic: what follows runs only when list did not.
func leaves(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	switch s := list[len(list)-1].(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			id, ok := ast.Unparen(call.Fun).(*ast.Ident)
			return ok && id.Name == "panic"
		}
	}
	return false
}

// isBreak reports whether s is a break, which leaves a switch for what
// follows it.
func isBreak(s ast.Stmt) bool {
	b, ok := s.(*ast.BranchStmt)
	return ok && b.Tok == token.BREAK
}

func (c *checker) clausesSet(body *ast.BlockStmt, v *types.Var) bool {
	hasDefault := false
	for _, s := range body.List {
		cc := s.(*ast.CaseClause)
		hasDefault = hasDefault || cc.List == nil
		exits := leaves(cc.Body) && !isBreak(cc.Body[len(cc.Body)-1])
		if !exits && !slices.ContainsFunc(cc.Body, func(s ast.Stmt) bool { return c.sets(s, v) }) {
			return false
		}
	}
	return hasDefault
}

func (c *checker) isVar(e ast.Expr, v *types.Var) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && c.pass.TypesInfo.Uses[id] == v
}

func (c *checker) reportTypedNil(site string, r ast.Expr, v *types.Var, result types.Type) {
	what, held := "pointer", "pointer"
	switch v.Type().Underlying().(type) {
	case *types.Slice:
		what, held = "slice", "slice"
	case *types.Map:
		what, held = "map", "map"
	case *types.Chan:
		what, held = "channel", "channel"
	case *types.Signature:
		what, held = "func", "func"
	}
	vt := types.TypeString(v.Type(), c.qualifier)
	rt := types.TypeString(result, c.qualifier)
	c.report(r, TypedNil, fmt.Sprintf(msgTypedNil, site, v.Name(), rt, v.Name(), what+" ("+vt+")", held, v.Name(), rt))
}

// declaredUnset is every variable body declares by var with no value whose
// type is a nilable concrete type, outside func literals, and whose address
// body never takes.
func (c *checker) declaredUnset(body *ast.BlockStmt) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	var addressed []*types.Var
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if id, ok := ast.Unparen(n.X).(*ast.Ident); ok && n.Op == token.AND {
				if v, ok := c.pass.TypesInfo.Uses[id].(*types.Var); ok {
					addressed = append(addressed, v)
				}
			}
		case *ast.FuncLit:
			return false
		case *ast.ValueSpec:
			if len(n.Values) > 0 {
				break
			}
			for _, name := range n.Names {
				if v, ok := c.pass.TypesInfo.Defs[name].(*types.Var); ok && nilable(v.Type()) {
					out[v] = true
				}
			}
		}
		return true
	})
	for _, v := range addressed {
		delete(out, v)
	}
	return out
}

func nilable(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature:
		return true
	}
	return false
}

func (c *checker) unsetVar(e ast.Expr, unset map[*types.Var]bool) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := c.pass.TypesInfo.Uses[id].(*types.Var)
	if !unset[v] {
		return nil
	}
	return v
}

// nilTested reports whether an if, or a case of a switch with no tag, on
// the path to the return compares v with nil.
func (c *checker) nilTested(path []ast.Node, v *types.Var) bool {
	for _, n := range path {
		var conds []ast.Expr
		switch n := n.(type) {
		case *ast.IfStmt:
			conds = []ast.Expr{n.Cond}
		case *ast.CaseClause:
			conds = n.List
		}
		for _, cond := range conds {
			if c.comparesNil(cond, v) {
				return true
			}
		}
	}
	return false
}

// comparesNil reports whether cond compares v with nil anywhere in it.
func (c *checker) comparesNil(cond ast.Expr, v *types.Var) bool {
	found := false
	ast.Inspect(cond, func(n ast.Node) bool {
		b, ok := n.(*ast.BinaryExpr)
		if ok && (b.Op == token.NEQ || b.Op == token.EQL) && (c.isVarNil(b.X, b.Y, v) || c.isVarNil(b.Y, b.X, v)) {
			found = true
		}
		return !found
	})
	return found
}

func (c *checker) isVarNil(x, y ast.Expr, v *types.Var) bool {
	return c.isVar(x, v) && c.pass.TypesInfo.Types[y].IsNil()
}
