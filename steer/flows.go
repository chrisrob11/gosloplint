package steer

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/types/typeutil"
)

// flowFunc receives a value v, of type vt (nil for nil), landing in a
// variable, field, element, parameter or result of type to; call is the
// call v is an argument of. A call returned whole as several results is
// v for each, vt its result there.
type flowFunc func(to types.Type, v ast.Expr, vt types.Type, call *ast.CallExpr)

// flows calls fn for every value under n that is assigned, declared with
// a type, returned, sent, passed or put into a composite literal. sig is
// the signature of the function n's return statements belong to.
func (c *checker) flows(n ast.Node, sig *types.Signature, fn flowFunc) {
	info := c.pass.TypesInfo
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if f, ok := info.Defs[n.Name].(*types.Func); ok && n.Body != nil {
				c.flows(n.Body, f.Signature(), fn)
			}
			return false
		case *ast.FuncLit:
			s, _ := info.TypeOf(n).(*types.Signature)
			c.flows(n.Body, s, fn)
			return false
		case *ast.ReturnStmt:
			if sig == nil {
				break
			}
			if tuple, ok := info.TypeOf(soleResult(n)).(*types.Tuple); ok && tuple.Len() == sig.Results().Len() {
				for i := range tuple.Len() {
					fn(sig.Results().At(i).Type(), n.Results[0], tuple.At(i).Type(), nil)
				}
			}
			if len(n.Results) == sig.Results().Len() {
				for i, r := range n.Results {
					fn(sig.Results().At(i).Type(), r, c.valueType(r), nil)
				}
			}
		case *ast.AssignStmt:
			if tuple, ok := info.TypeOf(soleRHS(n)).(*types.Tuple); ok && n.Tok == token.ASSIGN && tuple.Len() == len(n.Lhs) {
				for i, l := range n.Lhs {
					fn(info.TypeOf(l), n.Rhs[0], tuple.At(i).Type(), nil)
				}
			}
			if n.Tok == token.ASSIGN && len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					fn(info.TypeOf(l), n.Rhs[i], c.valueType(n.Rhs[i]), nil)
				}
			}
		case *ast.ValueSpec:
			if n.Type != nil {
				for _, v := range n.Values {
					fn(info.TypeOf(n.Type), v, c.valueType(v), nil)
				}
			}
		case *ast.SendStmt:
			if ch, ok := typeUnder(info.TypeOf(n.Chan)).(*types.Chan); ok {
				fn(ch.Elem(), n.Value, c.valueType(n.Value), nil)
			}
		case *ast.CompositeLit:
			c.literalFlows(n, fn)
		case *ast.CallExpr:
			c.argFlows(n, fn)
		}
		return true
	})
}

// literalFlows reports each element of lit landing in its field or
// element type.
func (c *checker) literalFlows(lit *ast.CompositeLit, fn flowFunc) {
	t := typeUnder(c.pass.TypesInfo.TypeOf(lit))
	for i, e := range lit.Elts {
		v := e
		kv, keyed := e.(*ast.KeyValueExpr)
		if keyed {
			v = kv.Value
		}
		switch t := t.(type) {
		case *types.Struct:
			if f := structField(t, kv, i); f != nil {
				fn(f.Type(), v, c.valueType(v), nil)
			}
		case *types.Map:
			fn(t.Elem(), v, c.valueType(v), nil)
		case *types.Slice:
			fn(t.Elem(), v, c.valueType(v), nil)
		case *types.Array:
			fn(t.Elem(), v, c.valueType(v), nil)
		}
	}
}

// structField is the field of st that element i of a literal, kv if
// keyed, sets.
func structField(st *types.Struct, kv *ast.KeyValueExpr, i int) *types.Var {
	if kv == nil {
		if i < st.NumFields() {
			return st.Field(i)
		}
		return nil
	}
	id, ok := kv.Key.(*ast.Ident)
	if !ok {
		return nil
	}
	for f := range st.Fields() {
		if f.Name() == id.Name {
			return f
		}
	}
	return nil
}

// argFlows reports each argument of call landing in its parameter's type;
// a variadic parameter takes the element type unless the call spreads a
// slice.
func (c *checker) argFlows(call *ast.CallExpr, fn flowFunc) {
	info := c.pass.TypesInfo
	if tv, ok := info.Types[call.Fun]; !ok || tv.IsType() {
		return
	}
	sig, ok := typeUnder(info.TypeOf(call.Fun)).(*types.Signature)
	if !ok {
		return
	}
	params := sig.Params()
	for i, a := range call.Args {
		switch {
		case sig.Variadic() && i >= params.Len()-1 && !call.Ellipsis.IsValid():
			if s, ok := params.At(params.Len() - 1).Type().(*types.Slice); ok {
				fn(s.Elem(), a, c.valueType(a), call)
			}
		case i < params.Len():
			fn(params.At(i).Type(), a, c.valueType(a), call)
		}
	}
}

// soleResult is r's one result, or nil.
func soleResult(r *ast.ReturnStmt) ast.Expr {
	if len(r.Results) != 1 {
		return nil
	}
	return r.Results[0]
}

// soleRHS is a's one right-hand side, or nil.
func soleRHS(a *ast.AssignStmt) ast.Expr {
	if len(a.Rhs) != 1 {
		return nil
	}
	return a.Rhs[0]
}

// valueType is v's type, nil for nil.
func (c *checker) valueType(v ast.Expr) types.Type {
	tv := c.pass.TypesInfo.Types[v]
	if tv.IsNil() {
		return nil
	}
	return tv.Type
}

func typeUnder(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	return t.Underlying()
}

// emptyInterface reports whether t is any, interface{}, or a named type
// of either.
func emptyInterface(t types.Type) bool {
	it, ok := typeUnder(t).(*types.Interface)
	return ok && it.Empty()
}

// intoAny reports whether fn is called in the package, and every call's
// result lands in an any: a parameter, field, element or variable of that
// type. There a nil pointer would be a non-nil any, so any is the honest
// result. An argument of database/sql, which reads a nil pointer as NULL,
// does not count.
func (c *checker) intoAny(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	if c.anySinks == nil {
		c.anySinks = c.readAnySinks()
	}
	calls, sunk := 0, 0
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if callee, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func); ok && callee.Origin() == fn {
					calls++
					if c.anySinks[call] {
						sunk++
					}
				}
			}
			return true
		})
	}
	return calls > 0 && sunk == calls
}

// readAnySinks is every expression whose value lands in an any: passed,
// stored, returned or assigned as one, other than to database/sql. A
// call defining locals counts when every use of each any it defines is
// such a value (oldV, newV := hidden(...) passed on to add(path, oldV,
// newV)).
func (c *checker) readAnySinks() map[ast.Expr]bool {
	info := c.pass.TypesInfo
	sinks := map[ast.Expr]bool{}
	for _, f := range c.pass.Files {
		c.flows(f, nil, func(to types.Type, v ast.Expr, _ types.Type, via *ast.CallExpr) {
			if emptyInterface(to) && (via == nil || !fromPackage(info, via, "database/sql")) {
				sinks[ast.Unparen(v)] = true
			}
		})
	}
	uses := map[*types.Var][]*ast.Ident{}
	for id, obj := range info.Uses {
		if v, ok := obj.(*types.Var); ok {
			uses[v] = append(uses[v], id)
		}
	}
	sunk := func(id ast.Expr) bool {
		ident, ok := id.(*ast.Ident)
		v, isVar := info.Defs[ident].(*types.Var)
		if !ok || !isVar || !emptyInterface(v.Type()) {
			return true
		}
		return !slices.ContainsFunc(uses[v], func(u *ast.Ident) bool { return !sinks[u] })
	}
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || as.Tok != token.DEFINE {
				return true
			}
			for i, rhs := range as.Rhs {
				lhs := as.Lhs
				if len(as.Rhs) > 1 {
					lhs = as.Lhs[i : i+1]
				}
				if _, ok := ast.Unparen(rhs).(*ast.CallExpr); ok && !slices.ContainsFunc(lhs, func(e ast.Expr) bool { return !sunk(e) }) {
					sinks[ast.Unparen(rhs)] = true
				}
			}
			return true
		})
	}
	return sinks
}

// fromPackage reports whether call calls a function or method of the
// package of path.
func fromPackage(info *types.Info, call *ast.CallExpr, path string) bool {
	fn, ok := typeutil.Callee(info, call).(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == path
}

// converted is every concrete type the package's non-test files convert
// to one of its named interfaces, by assignment, return, argument or
// literal element: an implementation in use, wherever it is declared.
func (c *checker) converted(named *types.Named) []types.Type {
	if c.conversions == nil {
		c.conversions = map[*types.Named][]types.Type{}
		for _, f := range c.pass.Files {
			if c.testFile(f) {
				continue
			}
			c.flows(f, nil, func(to types.Type, _ ast.Expr, vt types.Type, _ *ast.CallExpr) {
				iface, ok := types.Unalias(to).(*types.Named)
				if !ok || iface.Obj().Pkg() != c.pass.Pkg || !types.IsInterface(iface) || vt == nil || types.IsInterface(vt) {
					return
				}
				c.conversions[iface] = append(c.conversions[iface], vt)
			})
		}
	}
	return c.conversions[named]
}

// asserted reports whether the package's non-test files type-assert to
// named or list it in a type switch: an optional capability a value is
// asked for, not an abstraction over one type.
func (c *checker) asserted(named *types.Named) bool {
	if c.assertions == nil {
		c.assertions = map[*types.Named]bool{}
		mark := func(e ast.Expr) {
			if n, ok := types.Unalias(c.pass.TypesInfo.TypeOf(e)).(*types.Named); ok {
				c.assertions[n] = true
			}
		}
		for _, f := range c.pass.Files {
			if c.testFile(f) {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.TypeAssertExpr:
					if n.Type != nil {
						mark(n.Type)
					}
				case *ast.TypeSwitchStmt:
					for _, s := range n.Body.List {
						for _, e := range s.(*ast.CaseClause).List {
							mark(e)
						}
					}
				}
				return true
			})
		}
	}
	return c.assertions[named]
}

func (c *checker) testFile(f *ast.File) bool {
	return strings.HasSuffix(c.pass.Fset.Position(f.Pos()).Filename, "_test.go")
}
