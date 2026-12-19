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
// v for each, vt its result there. elem is true when v lands as one
// element of a collection: a slice, array or map literal's, an index
// assignment's, or a variadic argument's.
type flowFunc func(to types.Type, v ast.Expr, vt types.Type, call *ast.CallExpr, elem bool)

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
					fn(sig.Results().At(i).Type(), n.Results[0], tuple.At(i).Type(), nil, false)
				}
			}
			if len(n.Results) == sig.Results().Len() {
				for i, r := range n.Results {
					fn(sig.Results().At(i).Type(), r, c.valueType(r), nil, false)
				}
			}
		case *ast.AssignStmt:
			if tuple, ok := info.TypeOf(soleRHS(n)).(*types.Tuple); ok && n.Tok == token.ASSIGN && tuple.Len() == len(n.Lhs) {
				for i, l := range n.Lhs {
					fn(info.TypeOf(l), n.Rhs[0], tuple.At(i).Type(), nil, isIndex(l))
				}
			}
			if n.Tok == token.ASSIGN && len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					fn(info.TypeOf(l), n.Rhs[i], c.valueType(n.Rhs[i]), nil, isIndex(l))
				}
			}
		case *ast.ValueSpec:
			if n.Type != nil {
				for _, v := range n.Values {
					fn(info.TypeOf(n.Type), v, c.valueType(v), nil, false)
				}
			}
		case *ast.SendStmt:
			if ch, ok := typeUnder(info.TypeOf(n.Chan)).(*types.Chan); ok {
				fn(ch.Elem(), n.Value, c.valueType(n.Value), nil, false)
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
				fn(f.Type(), v, c.valueType(v), nil, false)
			}
		case *types.Map:
			fn(t.Elem(), v, c.valueType(v), nil, true)
		case *types.Slice:
			fn(t.Elem(), v, c.valueType(v), nil, true)
		case *types.Array:
			fn(t.Elem(), v, c.valueType(v), nil, true)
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
				fn(s.Elem(), a, c.valueType(a), call, true)
			}
		case i < params.Len():
			fn(params.At(i).Type(), a, c.valueType(a), call, false)
		}
	}
}

// isIndex reports whether e is an index expression: a map's or slice's
// element assigned.
func isIndex(e ast.Expr) bool {
	_, ok := ast.Unparen(e).(*ast.IndexExpr)
	return ok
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

// landing reports where the results of obj's calls (obj a function, or a
// variable holding a func literal) land: intoAny when some call's lands
// as one value in an any (a parameter, field, variable or result, or a
// side of == or != against one), where a nil pointer is a non-nil any;
// intoSQL when some call's is an argument of database/sql. An element of
// a slice or map of any, variadic arguments included, is neither: what
// reads a collection reads a nil pointer as nil.
func (c *checker) landing(obj types.Object) (intoAny, intoSQL bool) {
	if obj == nil {
		return false, false
	}
	if c.anySinks == nil {
		c.anySinks, c.sqlArgs = c.readAnySinks()
	}
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && calls(c.pass.TypesInfo, call, obj) {
				intoAny = intoAny || c.anySinks[call]
				intoSQL = intoSQL || c.sqlArgs[call]
			}
			return true
		})
	}
	return intoAny, intoSQL
}

// calls reports whether call calls obj, a function or a variable.
func calls(info *types.Info, call *ast.CallExpr, obj types.Object) bool {
	switch callee := typeutil.Callee(info, call).(type) {
	case *types.Func:
		return callee.Origin() == obj
	case *types.Var:
		return callee == obj
	}
	return false
}

// callFlows calls fn for every place a call of obj, as it stands, lands:
// the type it lands as, and whether as an element of a collection.
func (c *checker) callFlows(obj types.Object, fn func(to types.Type, elem bool)) {
	for _, f := range c.pass.Files {
		c.flows(f, nil, func(to types.Type, v ast.Expr, _ types.Type, _ *ast.CallExpr, elem bool) {
			if call, ok := ast.Unparen(v).(*ast.CallExpr); ok && calls(c.pass.TypesInfo, call, obj) {
				fn(to, elem)
			}
		})
	}
}

// readAnySinks is every expression whose value lands as one value in an
// any: passed, stored, returned or assigned as one, or compared with ==
// or != against one; and every argument of database/sql. A call defining
// locals is a sink when every use of each any it defines is one (oldV,
// newV := hidden(...) passed on to add(path, oldV, newV)).
func (c *checker) readAnySinks() (sinks, sqlArgs map[ast.Expr]bool) {
	info := c.pass.TypesInfo
	sinks, sqlArgs = map[ast.Expr]bool{}, map[ast.Expr]bool{}
	for _, f := range c.pass.Files {
		c.flows(f, nil, func(to types.Type, v ast.Expr, _ types.Type, via *ast.CallExpr, elem bool) {
			switch {
			case !emptyInterface(to):
			case via != nil && fromPackage(info, via, "database/sql"):
				sqlArgs[ast.Unparen(v)] = true
			case !elem:
				sinks[ast.Unparen(v)] = true
			}
		})
		ast.Inspect(f, func(n ast.Node) bool {
			b, ok := n.(*ast.BinaryExpr)
			if !ok || b.Op != token.EQL && b.Op != token.NEQ || info.Types[b.X].IsNil() || info.Types[b.Y].IsNil() {
				return true
			}
			if emptyInterface(info.TypeOf(b.Y)) {
				sinks[ast.Unparen(b.X)] = true
			}
			if emptyInterface(info.TypeOf(b.X)) {
				sinks[ast.Unparen(b.Y)] = true
			}
			return true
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
	return sinks, sqlArgs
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
			c.flows(f, nil, func(to types.Type, _ ast.Expr, vt types.Type, _ *ast.CallExpr, _ bool) {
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

// assertedResult reports whether some call of obj has its result
// type-asserted or type-switched, directly or through the local it is
// assigned to (v := f(); s, ok := v.(string)): the assertion a concrete
// result type would remove. Test files count where tests is set.
func (c *checker) assertedResult(obj types.Object, tests bool) bool {
	if obj == nil {
		return false
	}
	found := false
	locals := c.resultLocals(obj)
	for _, f := range c.pass.Files {
		if !tests && strings.HasSuffix(c.pass.Fset.Position(f.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			ta, ok := n.(*ast.TypeAssertExpr)
			if !ok || found {
				return !found
			}
			switch x := ast.Unparen(ta.X).(type) {
			case *ast.CallExpr:
				found = calls(c.pass.TypesInfo, x, obj)
			case *ast.Ident:
				found = locals[c.pass.TypesInfo.Uses[x]]
			}
			return !found
		})
	}
	return found
}

// resultLocals is the locals a call of obj is assigned to with := or var.
func (c *checker) resultLocals(obj types.Object) map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Rhs) != 1 {
				return true
			}
			if call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr); ok && calls(c.pass.TypesInfo, call, obj) {
				for _, l := range as.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						out[c.pass.TypesInfo.ObjectOf(id)] = true
					}
				}
			}
			return true
		})
	}
	return out
}

// mixedIn reports whether a map or slice of t that holds obj's result holds
// one made elsewhere too: a struct in place of obj's does not fit beside it.
// The two are put in by one function.
func (c *checker) mixedIn(obj types.Object, t types.Type) bool {
	if obj == nil || types.IsInterface(t) {
		return false // an any holds a struct as well as a map
	}
	locals := c.resultLocals(obj)
	for _, f := range c.pass.Files {
		for _, d := range f.Decls {
			own, others := false, false
			c.flows(d, nil, func(to types.Type, v ast.Expr, _ types.Type, via *ast.CallExpr, elem bool) {
				if !elem || via != nil && !isBuiltinCall(c.pass.TypesInfo, via, "append") || !types.Identical(to, t) {
					return
				}
				switch x := ast.Unparen(v).(type) {
				case *ast.CallExpr:
					if calls(c.pass.TypesInfo, x, obj) {
						own = true
						return
					}
				case *ast.Ident:
					if locals[c.pass.TypesInfo.Uses[x]] {
						own = true
						return
					}
				case *ast.CompositeLit:
					return // its keys fit the same struct
				}
				others = true
			})
			if own && others {
				return true
			}
		}
	}
	return false
}

func isBuiltinCall(info *types.Info, call *ast.CallExpr, name string) bool {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	return ok && isBuiltin(info, id, name)
}

// readAtOnce reports whether every call of obj, unexported, is indexed by a
// constant where it is made, and there is one.
func (c *checker) readAtOnce(obj types.Object) bool {
	if obj == nil || obj.Exported() {
		return false
	}
	made, indexed := 0, 0
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.IndexExpr:
				if call, ok := ast.Unparen(n.X).(*ast.CallExpr); ok && calls(c.pass.TypesInfo, call, obj) && c.pass.TypesInfo.Types[n.Index].Value != nil {
					indexed++
				}
			case *ast.CallExpr:
				if calls(c.pass.TypesInfo, n, obj) {
					made++
				}
			}
			return true
		})
	}
	return made > 0 && made == indexed
}

// resultArgs calls fn for each argument that is a call of obj, or a local
// assigned one, with the parameter type it lands as and the call it is
// passed to.
func (c *checker) resultArgs(obj types.Object, fn func(to types.Type, via *ast.CallExpr)) {
	if obj == nil {
		return
	}
	info := c.pass.TypesInfo
	locals := c.resultLocals(obj)
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sig, ok := types.Unalias(info.TypeOf(call.Fun)).(*types.Signature)
			if !ok {
				return true
			}
			for i, a := range call.Args {
				hit := false
				switch x := ast.Unparen(a).(type) {
				case *ast.CallExpr:
					hit = calls(info, x, obj)
				case *ast.Ident:
					hit = locals[info.Uses[x]]
				}
				if !hit || sig.Params().Len() == 0 {
					continue
				}
				p := sig.Params().At(min(i, sig.Params().Len()-1)).Type()
				if sig.Variadic() && i >= sig.Params().Len()-1 {
					p = p.(*types.Slice).Elem()
				}
				fn(p, call)
			}
			return true
		})
	}
}

// forwarded reports whether a local holding obj's result is returned,
// stored or sent as a t: the function, field or channel there takes that
// type, as a call passing the result on as it stands does.
func (c *checker) forwarded(obj types.Object, t types.Type) bool {
	if obj == nil {
		return false
	}
	locals := c.resultLocals(obj)
	found := false
	for _, f := range c.pass.Files {
		c.flows(f, nil, func(to types.Type, v ast.Expr, _ types.Type, _ *ast.CallExpr, elem bool) {
			id, ok := ast.Unparen(v).(*ast.Ident)
			found = found || ok && !elem && locals[c.pass.TypesInfo.Uses[id]] && types.Identical(to, t)
		})
	}
	return found
}

// returnedUnchecked reports whether some function returns obj's results on
// as an it without looking at the error beside them: the call whole, or the
// local it assigned beside an error that is not nil. A concrete nil there
// becomes an it that is not nil.
func (c *checker) returnedUnchecked(obj types.Object, it types.Type) bool {
	if obj == nil {
		return false
	}
	info := c.pass.TypesInfo
	locals := c.resultLocals(obj)
	found := false
	for _, f := range c.pass.Files {
		c.flows(f, nil, func(to types.Type, v ast.Expr, _ types.Type, _ *ast.CallExpr, _ bool) {
			if call, ok := ast.Unparen(v).(*ast.CallExpr); ok && calls(info, call, obj) {
				found = found || types.Identical(to, it)
			}
		})
		ast.Inspect(f, func(n ast.Node) bool {
			r, ok := n.(*ast.ReturnStmt)
			if !ok || len(r.Results) < 2 || found {
				return !found
			}
			last := r.Results[len(r.Results)-1]
			if t := info.TypeOf(last); t == nil || info.Types[last].IsNil() || !types.Implements(t, errorType) {
				return true
			}
			found = slices.ContainsFunc(r.Results[:len(r.Results)-1], func(e ast.Expr) bool {
				id, ok := ast.Unparen(e).(*ast.Ident)
				return ok && locals[info.Uses[id]]
			})
			return true
		})
	}
	return found
}

// replacesParam reports whether a local holding obj's result is assigned
// to a parameter (node = merged, where node is what a walker of generic
// maps was given): the parameter's type is the one the result must have.
func (c *checker) replacesParam(obj types.Object) bool {
	info := c.pass.TypesInfo
	locals := c.resultLocals(obj)
	for _, f := range c.pass.Files {
		for n := range ast.Preorder(f) {
			as, ok := n.(*ast.AssignStmt)
			if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
				continue
			}
			for i, r := range as.Rhs {
				from, ok := ast.Unparen(r).(*ast.Ident)
				if !ok || !locals[info.Uses[from]] {
					continue
				}
				to, ok := as.Lhs[i].(*ast.Ident)
				if !ok {
					continue
				}
				if v, ok := info.Uses[to].(*types.Var); ok && v.Kind() == types.ParamVar {
					return true
				}
			}
		}
	}
	return false
}

// needsMap reports whether call reads its argument's keys where a struct
// has none of them: it encodes a format other than JSON, where json tags
// mean nothing (its package's path names toml or yaml, or an argument
// names the format, metadecoders.TOML), executes a template, whose
// {{.name}} would have to become {{.Name}}, or writes Redis fields.
func needsMap(info *types.Info, call *ast.CallExpr) bool {
	if fn, ok := typeutil.Callee(info, call).(*types.Func); ok && fn.Pkg() != nil {
		p := strings.ToLower(fn.Pkg().Path())
		if slices.ContainsFunc([]string{"toml", "yaml", "template", "redis"}, func(w string) bool { return strings.Contains(p, w) }) {
			return true
		}
	}
	for _, a := range call.Args {
		var name string
		switch x := ast.Unparen(a).(type) {
		case *ast.SelectorExpr:
			name = x.Sel.Name
		case *ast.Ident:
			name = x.Name
		}
		if l := strings.ToLower(name); l == "toml" || l == "yaml" {
			return true
		}
	}
	return false
}

// called reports whether the package's own code calls obj. A test calling
// a builder shows nothing about where its map goes.
func (c *checker) called(obj types.Object) bool {
	for _, f := range c.pass.Files {
		if c.testFile(f) {
			continue
		}
		for n := range ast.Preorder(f) {
			if call, ok := n.(*ast.CallExpr); ok && calls(c.pass.TypesInfo, call, obj) {
				return true
			}
		}
	}
	return false
}

// apiTakes reports whether the package's exported API holds values of type
// t: an exported field of an exported struct (Event.Payload
// map[string]any), or a parameter of another exported function
// (LogFeed(kind string, payload map[string]any)). It is asked only for an
// exported self the package never calls: its callers are elsewhere, and
// pass what it builds to that API. Where the package calls self, or self is
// unexported, the calls show where the map goes (see callFlows and
// resultArgs), and an API it never reaches says nothing about it.
func (c *checker) apiTakes(t types.Type, self types.Object) bool {
	if self == nil || !self.Exported() || c.called(self) {
		return false
	}
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		switch obj := scope.Lookup(name).(type) {
		case *types.TypeName:
			st, ok := obj.Type().Underlying().(*types.Struct)
			if !ok || !obj.Exported() || c.inTestFile(obj) {
				continue
			}
			for i := range st.NumFields() {
				if f := st.Field(i); f.Exported() && types.Identical(f.Type(), t) {
					return true
				}
			}
		case *types.Func:
			if obj == self || !obj.Exported() || c.inTestFile(obj) {
				continue
			}
			params := obj.Signature().Params()
			for i := range params.Len() {
				if types.Identical(params.At(i).Type(), t) {
					return true
				}
			}
		}
	}
	return false
}

func (c *checker) testFile(f *ast.File) bool {
	return strings.HasSuffix(c.pass.Fset.Position(f.Pos()).Filename, "_test.go")
}
