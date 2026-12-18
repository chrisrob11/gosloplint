package steer

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

const (
	msgAnyBare = "%s returns %s: every caller must type-assert to use it. " +
		"Return the concrete type, or a struct with a kind tag for a choice of types; take any only as a parameter"
	msgAnyGeneric = "%s returns %s, and %d types implement %s here: make the interface generic over the result " +
		"(%s[R any], with R in place of any), so each implementation names the type it returns and callers need no type assertion"
	msgAnyTyped = "%s returns %s, but every value it returns is %s: return %s, so callers need no type assertion"
	msgAnyNull  = "%s returns %s, but every value it returns is nil or %s: return *%s, nil for none, so callers need no type assertion; " +
		"database/sql and encoding/json read a nil pointer as NULL and null. Where a caller stores the result in an any, " +
		"test the pointer for nil before storing it: a nil *%s in an any is not nil"
	msgAnyParam = "%s returns its parameter %s unchanged as any: make it generic, [T any] with %s T and a T result, " +
		"so callers get back the type they passed"
	msgAnyShape = "%s returns %s built under fixed keys (%s): define a struct with json tags for that shape and return it, " +
		"so callers and the compiler know its fields"
	msgAnyPairs = "%s returns %s of key-value pairs: one misaligned pair logs !BADKEY at run time. " +
		"Return []slog.Attr (slog.String, slog.Int, ...) and log with LogAttrs, so the compiler checks each pair"
)

// origin is where a value returned as an any-holding type comes from.
type origin int

const (
	// passed is a value the function did not build: a parameter, a call's
	// result, a type assertion, an index, a field, or a map or slice filled
	// under keys known only at run time, through its address, or by a call.
	// Its shape is decided elsewhere, so any is honest.
	passed origin = iota
	// param is an any parameter returned as it came, never type-asserted
	// or assigned.
	param
	// shaped is a map built under constant string keys only, or a slice of
	// such maps.
	shaped
	// pairs is a slice of alternating constant string keys and values.
	pairs
	// typed is a value of one concrete type.
	typed
	// mixed is a slice holding values of two or more concrete types.
	mixed
)

// anyValue is one returned value: its origin, the type to return instead
// when typed, the first keys when shaped, the parameter's name when param.
type anyValue struct {
	origin origin
	typ    types.Type
	keys   []string
	name   string
}

// funcBody is a function with a body whose returned values steer reads: its
// type, for its parameters' scope, and its body.
type funcBody struct {
	c    *checker
	ft   *ast.FuncType
	body *ast.BlockStmt
}

// anyResult reports the result res at pos of rc's function, which holds
// any, by what the function returns there; with no body, an interface
// method's, by its type alone.
func (c *checker) anyResult(rc resultCtx, res ast.Expr, pos int) {
	site, typ := rc.site, types.ExprString(res)
	if rc.body == nil {
		c.interfaceAny(rc, res, typ)
		return
	}
	vals, nils, ok := funcBody{c, rc.ft, rc.body}.returns(pos, rc.n)
	if !ok {
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyBare, site, typ))
		return
	}
	switch v, how := verdict(vals); how {
	case shaped:
		// A test builds a map for an API that takes one: a fixture, not a
		// shape the package owns.
		if !strings.HasSuffix(c.pass.Fset.Position(res.Pos()).Filename, "_test.go") {
			c.report(res, AnyShape, fmt.Sprintf(msgAnyShape, site, typ, quoteKeys(v.keys)))
		}
	case pairs:
		c.report(res, AnyPairs, fmt.Sprintf(msgAnyPairs, site, typ))
	case typed:
		conc := types.TypeString(v.typ, c.qualifier)
		switch {
		case !nils || nilable(v.typ):
			c.report(res, ReturnsAny, fmt.Sprintf(msgAnyTyped, site, typ, conc, conc))
		case !c.intoAny(rc.fn):
			// Every result landing in an any (a FieldChange.OldValue, an
			// any parameter) needs the untyped nil: a *T there is never nil.
			c.report(res, AnyNil, fmt.Sprintf(msgAnyNull, site, typ, conc, conc, conc))
		}
	case param:
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyParam, site, v.name, v.name))
	}
}

// interfaceAny reports an interface method's any result res. It leaves
// alone an any result of a method that also takes an any (a door for
// templates or reflection, as Param(key any) (any, error) is), a
// map[string]any (a document of keys the user writes: front matter,
// options), and a method another package's interface fixes. With two or
// more implementations in the package, the fix is a type parameter.
func (c *checker) interfaceAny(rc resultCtx, res ast.Expr, typ string) {
	t := c.pass.TypesInfo.TypeOf(res)
	switch {
	case emptyInterface(t) && takesAny(c.pass.TypesInfo, rc.ft), stringMapOfAny(t), c.mirrors(rc.fn):
	case c.implementations(rc.owner) >= 2:
		name := rc.owner.Obj().Name()
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyGeneric, rc.site, typ, c.implementations(rc.owner), name, name))
	default:
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyBare, rc.site, typ))
	}
}

// mirrors reports whether fn, an interface method, has the name and
// signature of a method of another package's interface the package can
// see, as Sys() any mirrors fs.FileInfo's: that interface fixes it.
func (c *checker) mirrors(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	for _, named := range c.interfaces() {
		if named.Obj().Pkg() == c.pass.Pkg {
			continue
		}
		for m := range named.Underlying().(*types.Interface).Methods() {
			if m.Name() == fn.Name() && types.Identical(m.Signature(), fn.Signature()) {
				return true
			}
		}
	}
	return false
}

func takesAny(info *types.Info, ft *ast.FuncType) bool {
	return ft.Params != nil && slices.ContainsFunc(ft.Params.List, func(f *ast.Field) bool { return emptyInterface(info.TypeOf(f.Type)) })
}

func stringMapOfAny(t types.Type) bool {
	m, ok := typeUnder(t).(*types.Map)
	if !ok {
		return false
	}
	b, ok := m.Key().Underlying().(*types.Basic)
	return ok && b.Kind() == types.String && emptyInterface(m.Elem())
}

// implementations counts the package-level types of the package's
// non-test files that implement named; 0 for nil.
func (c *checker) implementations(named *types.Named) int {
	if named == nil {
		return 0
	}
	it := named.Underlying().(*types.Interface)
	n := 0
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() || c.inTestFile(tn) || types.IsInterface(tn.Type()) {
			continue
		}
		if types.Implements(tn.Type(), it) || types.Implements(types.NewPointer(tn.Type()), it) {
			n++
		}
	}
	return n
}

// verdict is what vals, the non-nil values a function returns at one
// position, call for: shaped or pairs when some value is one and the rest
// are that or passed; typed or param when all are, of one type or one
// parameter; passed, reporting nothing, otherwise. A function returning
// values it did not build, or of several types, has no better type.
func verdict(vals []anyValue) (anyValue, origin) {
	if len(vals) == 0 {
		return anyValue{}, passed
	}
	for _, o := range []origin{shaped, pairs} {
		i := slices.IndexFunc(vals, func(v anyValue) bool { return v.origin == o })
		if i >= 0 && !slices.ContainsFunc(vals, func(v anyValue) bool { return v.origin != o && v.origin != passed }) {
			return vals[i], o
		}
	}
	first := vals[0]
	same := func(v anyValue) bool {
		switch first.origin {
		case typed:
			return v.origin == typed && types.Identical(v.typ, first.typ)
		case param:
			return v.origin == param && v.name == first.name
		}
		return false
	}
	if !slices.ContainsFunc(vals, func(v anyValue) bool { return !same(v) }) {
		return first, first.origin
	}
	return anyValue{}, passed
}

// returns is the non-nil values body's return statements, outside func
// literals, return at pos, and whether one returns nil there. A call's
// results returned whole give the call's result at pos, a value passed. A
// bare return makes the answer unknown.
func (f funcBody) returns(pos, n int) (vals []anyValue, nils, known bool) {
	known = true
	ast.Inspect(f.body, func(node ast.Node) bool {
		switch r := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			switch {
			case len(r.Results) == n && f.c.pass.TypesInfo.Types[r.Results[pos]].IsNil():
				nils = true
			case len(r.Results) == n:
				vals = append(vals, f.valueOf(r.Results[pos], 0))
			case len(r.Results) == 1 && n > 1:
				vals = append(vals, anyValue{origin: passed})
			default:
				known = false
			}
		}
		return known
	})
	return vals, nils, known
}

// valueOf is where e, returned or put into a returned map or slice, comes
// from; depth bounds the locals followed through each other.
func (f funcBody) valueOf(e ast.Expr, depth int) anyValue {
	c := f.c
	e = ast.Unparen(e)
	t := c.pass.TypesInfo.TypeOf(e)
	if t == nil {
		return anyValue{origin: passed}
	}
	if k, _ := classify(c.pass.Pkg, t); k != anyKind {
		if _, unnamed := t.Underlying().(*types.Struct); types.IsInterface(t) || unnamed && types.Unalias(t) == t.Underlying() {
			// An unnamed struct has no name to return instead.
			return anyValue{origin: passed}
		}
		return anyValue{origin: typed, typ: t}
	}
	switch e := e.(type) {
	case *ast.CompositeLit:
		var b builder
		b.literal(c, e)
		return b.value(f, depth)
	case *ast.Ident:
		v, ok := c.pass.TypesInfo.Uses[e].(*types.Var)
		if !ok || depth > 2 {
			return anyValue{origin: passed}
		}
		if inside(f.body, v.Pos()) {
			return f.local(v, depth)
		}
		if v.Parent() == c.pass.TypesInfo.Scopes[f.ft] && !f.inspected(v) {
			if _, ok := types.Unalias(t).(*types.Interface); ok {
				return anyValue{origin: param, name: v.Name()}
			}
		}
	}
	return anyValue{origin: passed}
}

// builder gathers what a function puts into one map or slice: constant
// keys, the values put into a slice in chunks (a literal's elements, one
// append's arguments), and whether anything was put in another way.
type builder struct {
	passed bool
	keys   []string
	chunks [][]ast.Expr
}

// literal adds lit's keys and elements.
func (b *builder) literal(c *checker, lit *ast.CompositeLit) {
	var elems []ast.Expr
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			elems = append(elems, e)
			continue
		}
		if _, isMap := types.Unalias(c.pass.TypesInfo.TypeOf(lit)).Underlying().(*types.Map); !isMap {
			elems = append(elems, kv.Value)
			continue
		}
		b.key(c, kv.Key)
	}
	if len(elems) > 0 {
		b.chunks = append(b.chunks, elems)
	}
}

// key adds a map key, constant or not.
func (b *builder) key(c *checker, k ast.Expr) {
	tv := c.pass.TypesInfo.Types[k]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		b.passed = true
		return
	}
	b.keys = append(b.keys, constant.StringVal(tv.Value))
}

// value is what b built: passed if anything came in from elsewhere; shaped
// for keys alone; for a slice, pairs if every chunk is key-value pairs,
// shaped if every element is shaped, else typed by its elements' one type.
func (b *builder) value(f funcBody, depth int) anyValue {
	c := f.c
	switch {
	case b.passed, len(b.keys) == 0 && len(b.chunks) == 0:
		return anyValue{origin: passed}
	case len(b.chunks) == 0:
		return anyValue{origin: shaped, keys: b.keys}
	case len(b.keys) > 0:
		return anyValue{origin: passed}
	}
	if !slices.ContainsFunc(b.chunks, func(ch []ast.Expr) bool { return !c.keyValues(ch) }) {
		return anyValue{origin: pairs}
	}
	var vals []anyValue
	for _, ch := range b.chunks {
		for _, e := range ch {
			vals = append(vals, f.valueOf(e, depth+1))
		}
	}
	switch v, how := verdict(vals); how {
	case shaped:
		if !slices.ContainsFunc(vals, func(v anyValue) bool { return v.origin != shaped }) {
			return v
		}
	case typed:
		// A []any of one type is still []any for a ...any parameter:
		// database/sql's arguments, fmt's.
		return anyValue{origin: passed}
	case passed:
		if !slices.ContainsFunc(vals, func(v anyValue) bool { return v.origin != typed }) {
			return anyValue{origin: mixed}
		}
	}
	return anyValue{origin: passed}
}

// keyValues reports whether ch alternates constant string keys and values,
// as slog's ...any arguments do: an even number of elements, a constant
// string at every even position.
func (c *checker) keyValues(ch []ast.Expr) bool {
	if len(ch)%2 != 0 {
		return false
	}
	for i := 0; i < len(ch); i += 2 {
		tv := c.pass.TypesInfo.Types[ch[i]]
		if tv.Value == nil || tv.Value.Kind() != constant.String {
			return false
		}
	}
	return true
}

// local is where v, declared in the body, gets its value from, read off
// every write to it there: its initialiser and assignments, append's
// arguments, index assignments' keys and values. Its address taken, or v
// passed to a call other than append, makes it passed: the callee may
// fill it.
func (f funcBody) local(v *types.Var, depth int) anyValue {
	c := f.c
	info := c.pass.TypesInfo
	is := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && (info.Uses[id] == v || info.Defs[id] == v)
	}
	var b builder
	set := func(rhs ast.Expr) {
		switch r := ast.Unparen(rhs).(type) {
		case *ast.CompositeLit:
			b.literal(c, r)
		case *ast.CallExpr:
			id, ok := ast.Unparen(r.Fun).(*ast.Ident)
			switch {
			case ok && isBuiltin(info, id, "make"):
			case ok && isBuiltin(info, id, "append") && len(r.Args) > 0 && is(r.Args[0]) && !r.Ellipsis.IsValid():
				if len(r.Args) > 1 {
					b.chunks = append(b.chunks, r.Args[1:])
				}
			default:
				b.passed = true
			}
		default:
			b.passed = true
		}
	}
	ast.Inspect(f.body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if is(name) && i < len(n.Values) {
					set(n.Values[i])
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				rhs := ast.Expr(nil)
				if len(n.Rhs) == len(n.Lhs) {
					rhs = n.Rhs[i]
				}
				switch {
				case is(l) && rhs != nil:
					set(rhs)
				case is(l):
					b.passed = true
				case isIndexOf(l, is) && rhs != nil:
					b.key(c, l.(*ast.IndexExpr).Index)
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && is(n.X) {
				b.passed = true
			}
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && isBuiltin(info, id, "append") {
				return true
			}
			if slices.ContainsFunc(n.Args, is) {
				b.passed = true
			}
		case *ast.RangeStmt:
			if is(n.Key) || is(n.Value) {
				b.passed = true
			}
		}
		return true
	})
	return b.value(f, depth)
}

func isIndexOf(e ast.Expr, is func(ast.Expr) bool) bool {
	ix, ok := e.(*ast.IndexExpr)
	return ok && is(ix.X)
}

// inspected reports whether the body type-asserts or type-switches on v,
// so reads a value of unknown shape, or assigns it, so may return another.
func (f funcBody) inspected(v *types.Var) bool {
	found := false
	ast.Inspect(f.body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.TypeAssertExpr:
			found = f.c.isVar(n.X, v)
		case *ast.AssignStmt:
			found = slices.ContainsFunc(n.Lhs, func(e ast.Expr) bool { return f.c.isVar(e, v) })
		}
		return !found
	})
	return found
}

func inside(n ast.Node, p token.Pos) bool { return n.Pos() <= p && p < n.End() }

// quoteKeys lists up to three keys, quoted, then "..." for more.
func quoteKeys(keys []string) string {
	out := make([]string, 0, 4)
	for i, k := range keys {
		if i == 3 {
			out = append(out, "...")
			break
		}
		out = append(out, strconv.Quote(k))
	}
	return strings.Join(out, ", ")
}
