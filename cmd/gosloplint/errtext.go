package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

// errTextFuncs are the funcs of package strings whose first argument
// errtext reports an error's text in, and for EqualFold and Compare
// either argument.
var errTextFuncs = map[string]bool{
	"Contains": false, "HasPrefix": false, "HasSuffix": false, "Index": false, "LastIndex": false,
	"EqualFold": true, "Compare": true,
}

// errText is the errtext findings of units: an error's text matched, in
// the non-test files of units, and the test files too when tests is set.
// A match inside an Error or String method formats text rather than
// telling errors apart, and a match against a parameter of the enclosing
// func is a caller's (an assertion library's), so neither is reported.
func errText(units []fileUnit, tests bool) []expFinding {
	var out []expFinding
	for _, u := range units {
		if u.test && !tests {
			continue
		}
		et := errTexts{u.pkg.TypesInfo, textVars(u.pkg.TypesInfo, u.file)}
		params := paramVars(u.pkg.TypesInfo, u.file)
		report := func(pos token.Pos, e, other ast.Expr, how string) {
			if other != nil && params[varOf(et.info, other)] {
				return
			}
			msg := fmt.Sprintf("the text of %s %s: match the error with errors.Is or errors.As", et.source(e), how)
			if f, ok := u.finding(errtextName, pos, msg); ok {
				out = append(out, f)
			}
		}
		ast.Inspect(u.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				return !formatter(n)
			case *ast.CallExpr:
				if e, other, how := et.matchedBy(n); e != nil {
					report(n.Pos(), e, other, how)
				}
			case *ast.BinaryExpr:
				if n.Op != token.EQL && n.Op != token.NEQ {
					break
				}
				for _, pair := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
					if et.is(pair[0]) && !emptyString(et.info, pair[1]) {
						report(n.OpPos, pair[0], pair[1], "compared with "+n.Op.String())
						break
					}
				}
			case *ast.SwitchStmt:
				if n.Tag != nil && et.is(n.Tag) {
					report(n.Switch, n.Tag, nil, "switched on")
				}
			}
			return true
		})
	}
	return out
}

// errTexts tells an error's text: a call of the Error method of a value
// implementing error, or a local variable defined from one and never
// assigned again.
type errTexts struct {
	info *types.Info
	vars map[*types.Var]*ast.CallExpr
}

// errorType is the universe's error interface.
var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// is reports whether e is an error's text.
func (et errTexts) is(e ast.Expr) bool {
	return et.call(e) != nil
}

// call is the Error call whose text e is, or nil.
func (et errTexts) call(e ast.Expr) *ast.CallExpr {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		v, _ := et.info.Uses[id].(*types.Var)
		return et.vars[v]
	}
	if c, ok := e.(*ast.CallExpr); ok && errorCall(et.info, c) {
		return c
	}
	return nil
}

// source names the error whose text e is, as the code spells it.
func (et errTexts) source(e ast.Expr) string {
	c := et.call(e)
	return types.ExprString(c.Fun.(*ast.SelectorExpr).X)
}

// matchedBy is the argument of c holding an error's text, the text it is
// matched against when c is a func of strings, and how c matches it, or
// nil when c is not a match: a func of strings in errTextFuncs, or a func
// or Regexp method of regexp.
func (et errTexts) matchedBy(c *ast.CallExpr) (ast.Expr, ast.Expr, string) {
	fn, _ := calleeOf(et.info, c.Fun)
	if fn == nil || fn.Pkg() == nil || len(c.Args) == 0 {
		return nil, nil, ""
	}
	name := fn.Pkg().Name() + "." + fn.Name()
	switch fn.Pkg().Path() {
	case "strings":
		either, ok := errTextFuncs[fn.Name()]
		if !ok || fn.Signature().Recv() != nil {
			return nil, nil, ""
		}
		if et.is(c.Args[0]) {
			return c.Args[0], c.Args[1], "matched by " + name
		}
		if either && et.is(c.Args[1]) {
			return c.Args[1], c.Args[0], "matched by " + name
		}
	case "regexp":
		if !strings.HasPrefix(fn.Name(), "Match") && !strings.HasPrefix(fn.Name(), "Find") {
			return nil, nil, ""
		}
		if fn.Signature().Recv() != nil {
			name = "regexp.Regexp." + fn.Name()
		}
		for _, a := range c.Args {
			if et.is(a) {
				return a, nil, "matched by " + name
			}
		}
	}
	return nil, nil, ""
}

// formatter reports whether fd is an Error or String method, func()
// string, which builds a value's text and may inspect another error's.
func formatter(fd *ast.FuncDecl) bool {
	return fd.Recv != nil && (fd.Name.Name == "Error" || fd.Name.Name == "String") &&
		fd.Type.Params.NumFields() == 0 && fd.Type.Results.NumFields() == 1
}

// varOf is the variable e names, or nil.
func varOf(info *types.Info, e ast.Expr) *types.Var {
	v, _ := info.Uses[ident(e)].(*types.Var)
	return v
}

// paramVars is the parameters of f's funcs, and the local variables
// defined from one (expected := want) and never assigned again.
func paramVars(info *types.Info, f *ast.File) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	from := map[*types.Var]*types.Var{}
	changed := map[*types.Var]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncType:
			if n.Params != nil {
				for _, fd := range n.Params.List {
					for _, id := range fd.Names {
						if v, ok := info.Defs[id].(*types.Var); ok {
							out[v] = true
						}
					}
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				id, ok := l.(*ast.Ident)
				if !ok {
					continue
				}
				if v, ok := info.Defs[id].(*types.Var); ok && n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					if src := varOf(info, n.Rhs[i]); src != nil {
						from[v] = src
					}
				} else if v := varOf(info, id); v != nil {
					changed[v] = true
				}
			}
		}
		return true
	})
	for v, src := range from {
		if out[src] && !changed[v] {
			out[v] = true
		}
	}
	return out
}

// errorCall reports whether c calls the Error method, func() string, of a
// value implementing error.
func errorCall(info *types.Info, c *ast.CallExpr) bool {
	sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Error" || len(c.Args) != 0 {
		return false
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	sig, ok := s.Type().(*types.Signature)
	if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), types.Typ[types.String]) {
		return false
	}
	return types.Implements(s.Recv(), errorType)
}

// emptyString reports whether e is the constant "": comparing an error's
// text with it asks whether there is text, not which error it is.
func emptyString(info *types.Info, e ast.Expr) bool {
	tv, ok := info.Types[e]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == ""
}

// textVars is the local variables of f defined from an error's text and
// never assigned again or addressed, each with its Error call.
func textVars(info *types.Info, f *ast.File) map[*types.Var]*ast.CallExpr {
	out := map[*types.Var]*ast.CallExpr{}
	def := func(id *ast.Ident, e ast.Expr) {
		c, ok := ast.Unparen(e).(*ast.CallExpr)
		if v, isVar := info.Defs[id].(*types.Var); isVar && ok && v.Parent() != v.Pkg().Scope() && errorCall(info, c) {
			out[v] = c
		}
	}
	changed := map[*types.Var]bool{}
	use := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if v, isVar := info.Uses[id].(*types.Var); isVar {
				changed[v] = true
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				use(l)
				if id, ok := l.(*ast.Ident); ok && n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					def(id, n.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if len(n.Names) == len(n.Values) {
					def(id, n.Values[i])
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				use(n.X)
			}
		case *ast.IncDecStmt:
			use(n.X)
		}
		return true
	})
	for v := range changed {
		delete(out, v)
	}
	return out
}
