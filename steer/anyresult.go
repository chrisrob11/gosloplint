package steer

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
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
	msgAnyImpls = "%s returns %s, but every implementation here returns %s: return %s, so callers need no type assertion"
	msgAnyOK    = "%s returns %s, but every value it returns is %s, and nil only beside false: return %s, " +
		"its zero value beside false, so callers need no type assertion"
	msgAnyNull = "%s returns %s, but every value it returns is nil or %s: return *%s, nil for none, so callers need no type assertion; " +
		"database/sql and encoding/json read a nil pointer as NULL and null. Where a caller stores the result in an any, " +
		"test the pointer for nil before storing it: a nil *%s in an any is not nil"
	msgAnyDeref = "%s returns %s, nil or what its parameter %s points to: database/sql reads a nil pointer as NULL " +
		"and encoding/json writes null, so pass the pointer itself where %s is called and delete %s"
	msgAnyParam = "%s returns its parameter %s unchanged as any: make it generic, [T any] with %s T and a T result, " +
		"so callers get back the type they passed"
	msgAnyShape = "%s returns %s built under fixed keys (%s): define a struct with a field for each key (json tags where it is " +
		"encoded as JSON) and return it, so callers and the compiler know its fields%s"
	msgAnyOneKey = "%s returns %s with the one key %s, and every caller reads that key at once: return its value itself, not a map"
	msgAnyLocal  = "%s returns %s, but every value it returns is %s, whose type %s is declared inside a function: move the type to " +
		"package level, then return %s, so callers need no type assertion"
	msgAnyObject = "%s returns %s built as a Kubernetes %s object under fixed keys (%s): build it as k8s.io/api's typed %s " +
		"(networkingv1.NetworkPolicy for a NetworkPolicy, corev1.Pod for a Pod), so the compiler checks its fields, and convert it with " +
		"runtime.DefaultUnstructuredConverter.ToUnstructured where a map is needed"
	msgAnyPairs = "%s returns %s of key-value pairs: one misaligned pair logs !BADKEY at run time. " +
		"Return []slog.Attr (slog.String, slog.Int, slog.Any for a value of any type) and log with LogAttrs, so the compiler checks each pair; " +
		"a caller that appends its own pairs appends slog.Attr values instead, and one passing the pairs on as ...any " +
		"(slog.Info(msg, args...)) logs with LogAttrs(ctx, level, msg, attrs...)"
)

// opaque matches a doc comment saying why a result is any: it is opaque,
// callers type-assert it to a type it names, or it is exposed as any on
// purpose.
var opaque = regexp.MustCompile(`(?i)\bopaque\b|type[- ]assert(s|ed)? (it|them|the \w+) to\b|\b(exposed|returned|kept) as (an? )?(any|interface\{\})`)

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
	// kind is the constant "kind" key's value of a shaped map built with
	// an "apiVersion" key: a Kubernetes object.
	kind string
	// maybe are the keys of a shaped map not set on every path, nulls the
	// ones set to nil, from the functions whose map is handed back whole.
	maybe, nulls, from []string
	// expr is the returned expression, and at the result of a call, returned
	// whole, that this value is.
	expr ast.Expr
	at   int
	// funcs is set for a map holding func values, schema for a JSON Schema
	// ("type" beside "properties", "enum", ...).
	funcs, schema bool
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
//
// A doc comment saying why the result is any (callers type-assert it, it
// is opaque, it is exposed as any) is the author's answer, and leaves it
// alone.
func (c *checker) anyResult(rc resultCtx, res ast.Expr, pos int) {
	site, typ := rc.site, types.ExprString(res)
	if rc.doc != nil && opaque.MatchString(rc.doc.Text()) {
		return
	}
	if rc.body == nil {
		c.interfaceAny(rc, res, typ, pos)
		return
	}
	if c.testFixtureMethod(rc) {
		return
	}
	vals, nils, ok := funcBody{c, rc.ft, rc.body}.returns(pos, rc.n)
	if !ok {
		if !c.takesAny(rc.ft) && !c.filledByCall(rc, pos) {
			c.report(res, ReturnsAny, fmt.Sprintf(msgAnyBare, site, typ))
		}
		return
	}
	switch v, how := verdict(vals); how {
	case shaped:
		c.anyShape(rc, res, pos, v)
	case pairs:
		c.report(res, AnyPairs, fmt.Sprintf(msgAnyPairs, site, typ))
	case typed:
		c.anyTyped(rc, res, pos, v.typ, nils)
	case param:
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyParam, site, v.name, v.name))
	}
}

// filledByCall reports whether the named result at pos has its address
// taken in the body (json.Unmarshal(data, &top)): what fills it decides its
// shape, and any is the honest type of decoded data.
func (c *checker) filledByCall(rc resultCtx, pos int) bool {
	var names []*ast.Ident
	for _, f := range rc.ft.Results.List {
		names = append(names, f.Names...)
	}
	if pos >= len(names) {
		return false
	}
	v := c.pass.TypesInfo.Defs[names[pos]]
	found := false
	ast.Inspect(rc.body, func(n ast.Node) bool {
		if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND && v != nil {
			id, ok := ast.Unparen(u.X).(*ast.Ident)
			found = found || ok && c.pass.TypesInfo.Uses[id] == v
		}
		return !found
	})
	return found
}

// anyShape reports a result built under fixed keys, but for a test file's
// (a fixture for an API that takes a map) and one some slot dictates
// (Params(map[string]any), a registry of handlers returning
// (map[string]any, error)). A Kubernetes object is reported however it is
// passed on, in a module that has k8s.io's types, which convert to a map.
// It leaves alone what a struct cannot stand in for: see the cases below.
// A func literal called where it stands is a map literal with conditions,
// whose reader is where it lands.
func (c *checker) anyShape(rc resultCtx, res ast.Expr, pos int, v anyValue) {
	if strings.HasSuffix(c.pass.Fset.Position(res.Pos()).Filename, "_test.go") {
		return
	}
	t := c.pass.TypesInfo.TypeOf(res)
	dictated := c.apiTakes(t, rc.obj) || c.replacesParam(rc.obj)
	c.callFlows(rc.obj, func(to types.Type, elem bool) {
		dictated = dictated || !elem && types.Identical(to, t)
	})
	c.resultArgs(rc.obj, func(to types.Type, via *ast.CallExpr) {
		dictated = dictated || types.Identical(to, t) || needsMap(c.pass.TypesInfo, via)
	})
	shape, readable := c.shapeOf(rc, pos)
	fields, none := shape.fields(), c.returnsNone(rc.body, pos, rc.n)
	if none {
		fields = "; some path returns nil for none, so return a pointer to the struct" + fields
	}
	// A nil any that lands in an any is nil there, and a nil pointer is not.
	intoAny, _ := c.landing(rc.obj)
	typ := types.ExprString(res)
	switch {
	case v.kind != "" && c.moduleImports("k8s.io/"):
		c.report(res, AnyShape, fmt.Sprintf(msgAnyObject, rc.site, typ, v.kind, quoteKeys(v.keys), v.kind))
	case !readable, dictated, c.forwarded(rc.obj, t), c.namedObject(res), rc.inPlace, c.mixedIn(rc.obj, t),
		// A table of funcs looked up by name, and a JSON Schema, an open
		// vocabulary nested in itself.
		shape.funcs, shape.schema,
		// Code here asserts the value back to a map: a struct fails that, or
		// goes past it in silence.
		c.readAsMap(rc.obj),
		none && emptyInterface(t) && intoAny,
		// One path sets the key to nil and another leaves it out: a reader
		// tells a null from a missing key, and no one struct field does.
		slices.ContainsFunc(shape.nulls, func(k string) bool { return slices.Contains(shape.maybe, k) }):
	case len(shape.keys) == 1 && c.readAtOnce(rc.obj):
		c.report(res, AnyShape, fmt.Sprintf(msgAnyOneKey, rc.site, typ, quoteKeys(shape.keys)))
	default:
		c.report(res, AnyShape, fmt.Sprintf(msgAnyShape, rc.site, typ, quoteKeys(shape.keys), fields+c.insideMap(rc.obj)))
	}
}

// fields is what the struct for v's keys must keep of the map: a key left
// out on some path, and a null.
func (v anyValue) fields() string {
	out := ""
	switch n := len(v.maybe); {
	case n == 1:
		out += "; " + quoteAll(v.maybe) + " is not set on every path, so make such a field a pointer with omitempty, or a reader sees a zero value " +
			"where the key was missing"
	case n > 1 && n > 2*(len(v.keys)-n):
		always := slices.DeleteFunc(slices.Clone(v.keys), func(k string) bool { return slices.Contains(v.maybe, k) })
		out += "; no key is set on every path, so make every field"
		if len(always) > 0 {
			out = "; of the keys only " + quoteAll(always) + be(always) + "set on every path, so make every other field"
		}
		out += " a pointer with omitempty, or a reader sees a zero value where the key was missing"
	case n > 1:
		out += "; " + quoteAll(v.maybe) + " are not set on every path, so make each of those fields a pointer with omitempty, or a reader sees a " +
			"zero value where the key was missing"
	}
	if len(v.nulls) > 0 {
		out += "; " + quoteAll(v.nulls) + " can be null, so make it a pointer without omitempty"
	}
	if len(v.from) > 0 {
		out += "; return the same struct from " + list(v.from) + ", whose map is returned here as it is"
	}
	return out
}

func be(subject []string) string {
	if len(subject) == 1 {
		return " is "
	}
	return " are "
}

// quoteAll is keys quoted and listed, every one.
func quoteAll(keys []string) string {
	q := make([]string, len(keys))
	for i, k := range keys {
		q[i] = strconv.Quote(k)
	}
	return list(q)
}

// list joins words as a sentence does.
func list(words []string) string {
	if n := len(words); n > 1 {
		return strings.Join(words[:n-1], ", ") + " and " + words[n-1]
	}
	return strings.Join(words, "")
}

// namedObject reports whether res is a declared name for a JSON object
// (type object = map[string]any, gin.H): its author has said the map is
// the type.
func (c *checker) namedObject(res ast.Expr) bool {
	id := identOf(res)
	if id == nil {
		return false
	}
	tn, ok := c.pass.TypesInfo.Uses[id].(*types.TypeName)
	return ok && stringMapOfAny(tn.Type())
}

// moduleImports reports whether a package of the module imports a path
// starting with prefix; true where the module cannot be read.
func (c *checker) moduleImports(prefix string) bool {
	pkgs, ok := c.module()
	return !ok || slices.ContainsFunc(pkgs, func(p *modPkg) bool {
		for ip := range p.imports {
			if strings.HasPrefix(ip, prefix) {
				return true
			}
		}
		return false
	})
}

// anyTyped reports a result every value of which is t, or nil when nils.
// The fix for a nil beside false is t itself. Otherwise it leaves alone a
// result some caller stores or compares as an any, where a nil pointer
// would not be nil (setOpt(p, key, v) testing v != nil), and a nil slice or
// map some caller hands database/sql, where the untyped nil is NULL and a
// nil []byte is up to the driver. A nil or a parameter's pointee is fixed by
// passing the pointer.
func (c *checker) anyTyped(rc resultCtx, res ast.Expr, pos int, t types.Type, nils bool) {
	site, typ := rc.site, types.ExprString(res)
	conc := types.TypeString(t, c.qualifier)
	switch local, ok := c.nameable(t); {
	case !ok:
		// Another package's unexported type: no one here can write it.
		return
	case local != "":
		if !nils || nilable(t) {
			c.report(res, ReturnsAny, fmt.Sprintf(msgAnyLocal, site, typ, conc, local, conc))
		}
		return
	}
	if !nils {
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyTyped, site, typ, conc, conc))
		return
	}
	if c.nilBesideFalse(rc.body, pos, rc.n) {
		// An exported function hiding an unexported type behind any keeps
		// it out of its API on purpose: callers could not name it.
		if rc.fn == nil || !rc.fn.Exported() || exportedType(t) || !isNamed(t) {
			c.report(res, ReturnsAny, fmt.Sprintf(msgAnyOK, site, typ, conc, conc))
		}
		return
	}
	intoAny, intoSQL := c.landing(rc.obj)
	_, ptr := t.(*types.Pointer)
	switch {
	case intoAny:
	case nilable(t):
		if ptr || !intoSQL {
			c.report(res, ReturnsAny, fmt.Sprintf(msgAnyTyped, site, typ, conc, conc))
		}
	case !c.assertedResult(rc.obj, true):
		// A result that goes into SQL arguments, a JSON map or a %v, or
		// is stored in an any that is type-switched later, gains nothing
		// from a pointer, or breaks: only a caller's type assertion is
		// one the pointer removes.
	default:
		if p := c.derefsParam(rc, pos, t); p != "" {
			c.report(res, AnyNil, fmt.Sprintf(msgAnyDeref, site, typ, p, rc.site, rc.site))
			return
		}
		// The type assertions of tests alone are no reason for a pointer
		// that production code hands on as an any.
		if c.assertedResult(rc.obj, false) {
			c.report(res, AnyNil, fmt.Sprintf(msgAnyNull, site, typ, conc, conc, conc))
		}
	}
}

// nameable reports whether a result type can spell t: not when it holds
// another package's unexported type. local is the first type in it declared
// inside a function, which must move to package level first.
func (c *checker) nameable(t types.Type) (local string, ok bool) {
	ok = true
	var walk func(t types.Type)
	walk = func(t types.Type) {
		switch t := types.Unalias(t).(type) {
		case *types.Named:
			obj := t.Obj()
			switch {
			case obj.Pkg() == nil:
			case obj.Pkg() != c.pass.Pkg:
				ok = ok && obj.Exported()
			case obj.Parent() != obj.Pkg().Scope() && local == "":
				local = obj.Name()
			}
			for a := range t.TypeArgs().Types() {
				walk(a)
			}
		case *types.Pointer:
			walk(t.Elem())
		case *types.Slice:
			walk(t.Elem())
		case *types.Array:
			walk(t.Elem())
		case *types.Chan:
			walk(t.Elem())
		case *types.Map:
			walk(t.Key())
			walk(t.Elem())
		}
	}
	walk(t)
	return local, ok
}

func isNamed(t types.Type) bool {
	_, ok := types.Unalias(deref(t)).(*types.Named)
	return ok
}

// nilBesideFalse reports whether every return statement of body handing
// back nil at pos hands back the constant false at one bool position, the
// same in each: v, ok's none.
func (c *checker) nilBesideFalse(body *ast.BlockStmt, pos, n int) bool {
	info := c.pass.TypesInfo
	okAt := make([]bool, n)
	for i := range okAt {
		okAt[i] = i != pos
	}
	seen := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch r := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(r.Results) != n || !info.Types[r.Results[pos]].IsNil() {
				break
			}
			seen = true
			for i, e := range r.Results {
				tv := info.Types[e]
				okAt[i] = okAt[i] && tv.Value != nil && tv.Value.Kind() == constant.Bool && !constant.BoolVal(tv.Value)
			}
		}
		return true
	})
	return seen && slices.Contains(okAt, true)
}

// derefsParam is the name of the pointer parameter, of element type t,
// whose pointee is every non-nil value body returns at pos, or "".
func (c *checker) derefsParam(rc resultCtx, pos int, t types.Type) string {
	info := c.pass.TypesInfo
	var param *types.Var
	ok := true
	ast.Inspect(rc.body, func(node ast.Node) bool {
		switch r := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(r.Results) != rc.n || info.Types[r.Results[pos]].IsNil() {
				break
			}
			p := c.pointee(rc.ft, r.Results[pos])
			if p == nil || param != nil && p != param || !types.Identical(deref(p.Type()), t) {
				ok = false
			}
			param = p
		}
		return ok
	})
	if !ok || param == nil {
		return ""
	}
	return param.Name()
}

// pointee is the pointer parameter of ft that e dereferences, or nil.
func (c *checker) pointee(ft *ast.FuncType, e ast.Expr) *types.Var {
	star, ok := ast.Unparen(e).(*ast.StarExpr)
	if !ok {
		return nil
	}
	id, ok := ast.Unparen(star.X).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := c.pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || v.Kind() != types.ParamVar || v.Parent() != c.pass.TypesInfo.Scopes[ft] {
		return nil
	}
	if _, ptr := v.Type().(*types.Pointer); !ptr {
		return nil
	}
	return v
}

// interfaceAny reports an interface method's any result res at pos by what
// the package's implementations return there: one type from all, or a
// type each in an interface no collection holds (a type parameter). It
// leaves alone a method that also takes an any (Param(key any) (any,
// error)), a map[string]any, a method another package's interface fixes,
// and one whose implementations steer cannot read or that return several
// types (a JS eval's result, raw or compact events in one registry).
func (c *checker) interfaceAny(rc resultCtx, res ast.Expr, typ string, pos int) {
	t := c.pass.TypesInfo.TypeOf(res)
	if emptyInterface(t) && takesAny(c.pass.TypesInfo, rc.ft) || stringMapOfAny(t) || c.mirrors(rc.fn) || rc.fn == nil {
		return
	}
	got, ok := c.implResults(rc.owner, rc.fn.Name(), pos, rc.n)
	if !ok {
		return
	}
	if !slices.ContainsFunc(got, func(t types.Type) bool { return !types.Identical(t, got[0]) }) {
		conc := types.TypeString(got[0], c.qualifier)
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyImpls, rc.site, typ, conc, conc))
		return
	}
	if !c.heldInCollection(rc.owner) {
		name := rc.owner.Obj().Name()
		c.report(res, ReturnsAny, fmt.Sprintf(msgAnyGeneric, rc.site, typ, len(got), name, name))
	}
}

// implResults is the one concrete type each package-level implementation
// of owner returns at pos of its method name, in the package's non-test
// files; false when there is none, when one's method is not in them or
// returns no one type, or when a generic type has the method: Typed[T]
// erasing its T behind the interface.
func (c *checker) implResults(owner *types.Named, name string, pos, n int) ([]types.Type, bool) {
	if owner == nil {
		return nil, false
	}
	it := owner.Underlying().(*types.Interface)
	var out []types.Type
	scope := c.pass.Pkg.Scope()
	for _, tname := range scope.Names() {
		tn, ok := scope.Lookup(tname).(*types.TypeName)
		if !ok || tn.IsAlias() || c.inTestFile(tn) || types.IsInterface(tn.Type()) {
			continue
		}
		recv := types.Type(types.NewPointer(tn.Type()))
		if named, ok := tn.Type().(*types.Named); ok && named.TypeParams().Len() > 0 {
			if obj, _, _ := types.LookupFieldOrMethod(recv, true, c.pass.Pkg, name); obj != nil {
				return nil, false
			}
			continue
		}
		if !types.Implements(recv, it) {
			continue
		}
		m, _, _ := types.LookupFieldOrMethod(recv, true, c.pass.Pkg, name)
		fn, ok := m.(*types.Func)
		d := c.declOf(fn)
		if !ok || d == nil || d.Body == nil {
			return nil, false
		}
		vals, nils, known := funcBody{c, d.Type, d.Body}.returns(pos, n)
		v, how := verdict(vals)
		if !known || how != typed || nils && !nilable(v.typ) {
			return nil, false
		}
		out = append(out, v.typ)
	}
	return out, len(out) > 0
}

// heldInCollection reports whether a variable, parameter or field of the
// package holds named in a slice, array or map: a registry of mixed
// implementations, which one type parameter cannot type.
func (c *checker) heldInCollection(named *types.Named) bool {
	for _, obj := range c.pass.TypesInfo.Defs {
		v, ok := obj.(*types.Var)
		if !ok {
			continue
		}
		var elem types.Type
		switch u := types.Unalias(v.Type()).Underlying().(type) {
		case *types.Slice:
			elem = u.Elem()
		case *types.Array:
			elem = u.Elem()
		case *types.Map:
			elem = u.Elem()
		}
		if elem != nil && types.Identical(elem, named) {
			return true
		}
	}
	return false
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
				v := f.valueOf(r.Results[pos], 0)
				v.expr = ast.Unparen(r.Results[pos])
				vals = append(vals, v)
			case len(r.Results) == 1 && n > 1:
				vals = append(vals, anyValue{origin: passed, expr: ast.Unparen(r.Results[0]), at: pos})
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
			return f.local(v, e, depth)
		}
		if v.Kind() == types.ParamVar && v.Parent() == c.pass.TypesInfo.Scopes[f.ft] && !f.inspected(v) {
			if _, ok := types.Unalias(t).(*types.Interface); ok {
				return anyValue{origin: param, name: v.Name()}
			}
		}
	}
	return anyValue{origin: passed}
}

// builder gathers what a function puts into one map or slice: constant
// keys, the values put into a slice in chunks (a literal's elements, one
// append's arguments), whether anything was put in another way, and the
// constant kind of a Kubernetes object (a map with apiVersion and kind).
type builder struct {
	passed bool
	keys   []string
	chunks [][]ast.Expr
	kind   string
	// maybe are keys set on some paths only; nulls keys set to nil; funcs and typeName as anyValue's funcs and, for schema,
	// the constant value of the key "type".
	maybe, nulls []string
	funcs        bool
	typeName     string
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
		b.entry(c, kv.Key, kv.Value)
	}
	if len(elems) > 0 {
		b.chunks = append(b.chunks, elems)
	}
}

// entry reads the value under the constant key k.
func (b *builder) entry(c *checker, k, v ast.Expr) {
	info := c.pass.TypesInfo
	tv := info.Types[k]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return
	}
	key, val := constant.StringVal(tv.Value), info.Types[v]
	if val.IsNil() {
		b.nulls = append(b.nulls, key)
	}
	if _, ok := typeUnder(val.Type).(*types.Signature); ok {
		b.funcs = true
	}
	if val.Value == nil || val.Value.Kind() != constant.String {
		return
	}
	switch key {
	case "kind":
		b.kind = constant.StringVal(val.Value)
	case "type":
		b.typeName = constant.StringVal(val.Value)
	}
}

// schemaWords are the JSON Schema keywords that stand beside a type.
var schemaWords = []string{"properties", "items", "enum", "description", "required", "additionalProperties", "minimum", "maximum",
	"pattern", "format", "minItems", "maxItems", "minLength", "maxLength", "anyOf", "oneOf"}

// schema reports whether b is a JSON Schema: its type is one of the
// schema's own, beside a keyword that constrains it.
func (b *builder) schema() bool {
	return slices.Contains([]string{"object", "array", "string", "integer", "number", "boolean"}, b.typeName) &&
		slices.ContainsFunc(b.keys, func(k string) bool {
			return slices.Contains(schemaWords, k)
		})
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
		v := anyValue{origin: shaped, keys: unique(b.keys), maybe: b.maybe, nulls: b.nulls, funcs: b.funcs, schema: b.schema()}
		if slices.Contains(b.keys, "apiVersion") {
			v.kind = b.kind
		}
		return v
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
	switch _, how := verdict(vals); how {
	case shaped:
		if !slices.ContainsFunc(vals, func(v anyValue) bool { return v.origin != shaped }) {
			return join(vals)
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

// unique is s without repeats, in order.
func unique(s []string) []string {
	var out []string
	for _, x := range s {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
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
// fill it. use is where v is handed on, and tells which keys every path
// there has set.
func (f funcBody) local(v *types.Var, use *ast.Ident, depth int) anyValue {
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
				case isIndexOf(l, is):
					k := l.(*ast.IndexExpr).Index
					b.key(c, k)
					if rhs != nil {
						b.entry(c, k, rhs)
					}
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
	if len(b.keys) > 0 {
		always := f.keysAt(v, use)
		b.maybe = slices.DeleteFunc(unique(b.keys), func(k string) bool { return slices.Contains(always, k) })
	}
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

// takesAny reports whether ft has a parameter of type any, []any or
// ...any: a door for dynamic values, as a function backing a template
// func is (Hugo's doArithmetic(inputs []any) (any, error), whose result is
// an int64, a float64 or a string by its inputs). What it returns is
// decided by what it is given, and any is the type of that.
func (c *checker) takesAny(ft *ast.FuncType) bool {
	if ft.Params == nil {
		return false
	}
	for _, f := range ft.Params.List {
		e := f.Type
		if el, ok := e.(*ast.Ellipsis); ok {
			e = el.Elt
		}
		t := c.pass.TypesInfo.TypeOf(e)
		if t == nil {
			continue
		}
		if s, ok := t.(*types.Slice); ok {
			t = s.Elem()
		}
		if iface, ok := types.Unalias(t).(*types.Interface); ok && iface.Empty() {
			return true
		}
	}
	return false
}

// testFixtureMethod reports whether rc is a method declared in a test file
// on a type declared in a test file: a fixture whose method signature is
// what the test exercises, often through reflection (Count() any, read by
// an i18n plural lookup), not an API to tighten.
func (c *checker) testFixtureMethod(rc resultCtx) bool {
	if rc.fn == nil || rc.fn.Signature().Recv() == nil {
		return false
	}
	inTest := func(p token.Pos) bool { return strings.HasSuffix(c.pass.Fset.Position(p).Filename, "_test.go") }
	recv := rc.fn.Signature().Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	return ok && inTest(rc.fn.Pos()) && inTest(named.Obj().Pos())
}
