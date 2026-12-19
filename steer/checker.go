package steer

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/cfg"

	"github.com/chrisrob11/gosloplint/internal/camel"
	"github.com/chrisrob11/gosloplint/internal/header"
	"github.com/chrisrob11/gosloplint/internal/pkgpattern"
)

const (
	msgOneImplIface = "interface %s has one implementation in this package, %s, so its methods returning interfaces (%s) hide one type: " +
		"return %s from its constructor and let each caller declare the interface it needs"
	msgOneConcrete = "%s returns the interface %s, but every return statement returns %s: %s%s. " +
		"The interface hides nothing and costs callers a type assertion; a caller that needs it declares it where it accepts one"
	msgSoleImpl = "%s returns the interface %s, which only %s implements in this package: %s%s, " +
		"and declare the interface where a caller accepts it, once there is a second implementation%s"
	msgLibrary = ". Other modules can import this package: if it is a library they use, the change breaks their code, " +
		"so keep the interface and say that in a //gosloplint:ignore steer:sole-implementation"
	msgRecursion = "%s %s with no depth bound: a stack overflow is fatal and cannot be recovered. " +
		"Thread a depth parameter and return an error past a limit before descending"
)

// kind is what a result type is, for the return checks.
type kind int

const (
	concrete kind = iota
	anyKind
	ifaceKind
	// openKind is an interface returns-interface leaves alone: the
	// standard library's, or a sealed one. returns-one-concrete reads it.
	openKind
)

// checker runs the checks over one pass.
type checker struct {
	pass *analysis.Pass
	s    Settings
	// ifaces are the non-generic named interfaces with methods declared in
	// the package and the packages it imports, transitively; nil until read.
	ifaces []*types.Named
	// generic are the generic named interfaces with methods of the same
	// packages, read with ifaces.
	generic []*types.Named
	// asValue are the package's functions and methods used other than by a
	// call, as a callback is: the type it is passed as fixes its signature.
	asValue map[*types.Func]bool
	// other is what the files the build constraints leave out declare, and
	// tests what the package's test files declare; nil until read.
	other, tests *declared
	// funcVars are the variables of func type used other than by a call,
	// or whose call's results are returned; nil until read.
	funcVars map[*types.Var]bool
	// anySinks are the calls whose result lands in an any, sqlArgs the
	// arguments of database/sql, conversions the concrete types converted
	// to each package interface, assertions the types asserted to; each
	// nil until read.
	anySinks    map[ast.Expr]bool
	sqlArgs     map[ast.Expr]bool
	conversions map[*types.Named][]types.Type
	assertions  map[*types.Named]bool
	// soles caches soleImpl's answer per interface.
	soles map[*types.Named]types.Type
	// decls are the package's function declarations; nil until read.
	decls map[*types.Func]*ast.FuncDecl
	// graphs caches each body's control flow graph; maps is where the
	// package's maps held as an any go, nil until read.
	graphs map[*ast.BlockStmt]*cfg.CFG
	maps   *mapFlow
}

// resultCtx is the function whose results the return checks read: its
// label, type, body (nil for an interface method), its object (nil for a
// literal), what its callers call (its object, or the variable a literal
// is assigned to), its doc comment, the interface declaring it when it is
// an interface method, its number of results, and whether it is a literal
// called where it stands.
type resultCtx struct {
	site  string
	ft    *ast.FuncType
	body  *ast.BlockStmt
	fn    *types.Func
	obj   types.Object
	doc   *ast.CommentGroup
	owner *types.Named
	n     int
	// inPlace is set for func() map[string]any { ... }(): a map literal
	// with conditions in it.
	inPlace bool
}

func newChecker(pass *analysis.Pass, s Settings) *checker {
	return &checker{pass: pass, s: s}
}

func (c *checker) run() {
	c.asValue = usedAsValue(c.pass, true)
	forked := header.Forked(c.pass.Pkg.Path(), c.pass.Files)
	for _, f := range c.pass.Files {
		// A synced copy of the standard library's code follows upstream.
		if ast.IsGenerated(f) || forked || header.FromGo(f, c.pass.Fset.Position(f.Pos()).Filename) {
			continue
		}
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return false
			}
			stack = append(stack, n)
			if ft, ok := n.(*ast.FuncType); ok {
				c.results(ft, stack)
				c.typedNil(ft, stack)
			}
			return true
		})
	}
	c.oneImplInterfaces()
	newForwarder(c).run()
	if c.s.enabled(UnguardedRecursion) && pkgpattern.Any(c.s.RecursionPackages, c.pass.Pkg.Path()) {
		c.recursion()
	}
}

// recursion reports every recursive group of functions naming no depth.
func (c *checker) recursion() {
	for _, scc := range newCallGraph(c.pass).unguarded() {
		names := make([]string, len(scc))
		for i, n := range scc {
			names[i] = funcName(n.decl)
		}
		verb := "recurses"
		if len(names) > 1 {
			verb = "recurse"
		}
		c.report(scc[0].decl.Name, UnguardedRecursion, fmt.Sprintf(msgRecursion, strings.Join(names, ","), verb))
	}
}

func (c *checker) report(n ast.Node, check, msg string) {
	if !c.s.enabled(check) {
		return
	}
	c.pass.Report(analysis.Diagnostic{Pos: n.Pos(), Category: check, Message: check + ": " + msg})
}

// results reports ft's any and interface results by what its body returns.
// A signature something else fixes is left alone: a method an interface
// names, a function used as a value, a func literal taking its type from
// where it is used. So is an interface result with no body behind it, a
// func-typed field, parameter or type: the functions it holds are read
// where they are declared.
func (c *checker) results(ft *ast.FuncType, stack []ast.Node) {
	if ft.Results == nil {
		return
	}
	var decl *ast.FuncDecl
	var body *ast.BlockStmt
	switch p := stack[len(stack)-2].(type) {
	case *ast.FuncDecl:
		decl, body = p, p.Body
	case *ast.FuncLit:
		body = p.Body
	}
	if body != nil && decl == nil && c.litDictated(stack) {
		return
	}
	var fn *types.Func
	if decl != nil {
		fn, _ = c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
		if fn != nil && (c.asValue[fn] || c.dictated(decl)) {
			return
		}
	}
	rc := resultCtx{site: label(stack), ft: ft, body: body, fn: fn, n: ft.Results.NumFields()}
	switch {
	case decl != nil:
		rc.doc = decl.Doc
		if fn != nil {
			rc.obj = fn
		}
	case body != nil:
		rc.obj, rc.inPlace = c.litVar(stack), calledInPlace(stack)
	}
	if body == nil {
		if !interfaceMethod(stack) {
			return
		}
		rc.owner = c.methodOwner(stack)
		if f, ok := stack[len(stack)-2].(*ast.Field); ok && len(f.Names) == 1 {
			rc.fn, _ = c.pass.TypesInfo.Defs[f.Names[0]].(*types.Func)
		}
	}
	pos, ifacePos, ifaces := 0, -1, 0
	var iface ast.Expr
	for _, field := range ft.Results.List {
		t := c.pass.TypesInfo.TypeOf(field.Type)
		k, container := classify(c.pass.Pkg, t)
		for range max(1, len(field.Names)) {
			switch {
			case k == anyKind:
				c.anyResult(rc, field.Type, pos)
			case k != concrete && !container:
				ifaces, ifacePos, iface = ifaces+1, pos, field.Type
			}
			pos++
		}
	}
	if ifaces != 1 || body == nil || c.returnsNone(body, ifacePos, rc.n) {
		return
	}
	if decl != nil && c.soleImplementation(decl, iface) {
		return
	}
	c.oneConcrete(rc, iface, decl, ifacePos)
}

// calledInPlace reports whether the func literal on top of stack (its type
// last) is called where it is written.
func calledInPlace(stack []ast.Node) bool {
	if len(stack) < 3 {
		return false
	}
	call, ok := stack[len(stack)-3].(*ast.CallExpr)
	return ok && ast.Node(call.Fun) == stack[len(stack)-2]
}

// litVar is the variable the func literal on top of stack (its type last)
// is assigned to, or nil.
func (c *checker) litVar(stack []ast.Node) types.Object {
	if len(stack) < 3 {
		return nil
	}
	lit, ok := stack[len(stack)-2].(*ast.FuncLit)
	if !ok {
		return nil
	}
	var lhs, rhs []ast.Expr
	switch p := stack[len(stack)-3].(type) {
	case *ast.AssignStmt:
		lhs, rhs = p.Lhs, p.Rhs
	case *ast.ValueSpec:
		rhs = p.Values
		for _, n := range p.Names {
			lhs = append(lhs, n)
		}
	}
	i := slices.Index(rhs, ast.Expr(lit))
	if i < 0 || i >= len(lhs) {
		return nil
	}
	id, ok := lhs[i].(*ast.Ident)
	if !ok {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[id]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[id]
}

// declOf is fn's declaration in the package, or nil.
func (c *checker) declOf(fn *types.Func) *ast.FuncDecl {
	if fn == nil {
		return nil
	}
	if c.decls == nil {
		c.decls = map[*types.Func]*ast.FuncDecl{}
		for _, f := range c.pass.Files {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok {
					if obj, ok := c.pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
						c.decls[obj] = fd
					}
				}
			}
		}
	}
	return c.decls[fn.Origin()]
}

// returnsNone reports whether a return statement of body hands back nil
// at pos with no error beside it: nil for none. A concrete pointer result
// would make that a typed nil in every caller passing it on as the
// interface, as http.NewRequest takes its body.
func (c *checker) returnsNone(body *ast.BlockStmt, pos, n int) bool {
	info := c.pass.TypesInfo
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch r := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(r.Results) != n || !info.Types[r.Results[pos]].IsNil() {
				break
			}
			found = !slices.ContainsFunc(r.Results, func(e ast.Expr) bool {
				tv := info.Types[e]
				return !tv.IsNil() && tv.Type != nil && types.Implements(tv.Type, errorType)
			})
		}
		return !found
	})
	return found
}

// methodOwner is the named interface whose method's func type is on top
// of stack, or nil for an interface literal.
func (c *checker) methodOwner(stack []ast.Node) *types.Named {
	if len(stack) < 5 {
		return nil
	}
	ts, ok := stack[len(stack)-5].(*ast.TypeSpec)
	if !ok {
		return nil
	}
	tn, ok := c.pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
	if !ok {
		return nil
	}
	named, _ := tn.Type().(*types.Named)
	return named
}

// interfaceMethod reports whether the func type on top of stack is an
// interface's method.
func interfaceMethod(stack []ast.Node) bool {
	if len(stack) < 4 {
		return false
	}
	_, ok := stack[len(stack)-4].(*ast.InterfaceType)
	return ok
}

// oneConcrete reports the interface result iface at pos when every return
// statement of rc's body returns one concrete type there. It leaves alone
// a func type behind it (http.HandlerFunc), another platform's twin, an
// exported function hiding an unexported type, a standard library
// interface, a method or helper whose signature an interface fixes, and
// the shapes sibling, wraps, picksByCase and returnedUnchecked name.
func (c *checker) oneConcrete(rc resultCtx, iface ast.Expr, d *ast.FuncDecl, pos int) {
	t, nils, ok := c.concreteReturns(rc.body, pos, rc.n)
	if !ok {
		return
	}
	if _, adapter := t.Underlying().(*types.Signature); adapter {
		return
	}
	if d != nil && c.otherFiles().funcs[funcName(d)] {
		return
	}
	it := c.pass.TypesInfo.TypeOf(iface)
	named, _ := types.Unalias(it).(*types.Named)
	fn := rc.fn
	hidden := fn != nil && fn.Exported() && !exportedType(t)
	switch {
	case hidden && !c.hidesOne(named),
		named != nil && named.Obj().Pkg() != c.pass.Pkg && standard(named.Obj().Pkg()),
		d != nil && d.Recv != nil && fn != nil && c.namesMethod(fn),
		fn != nil && updatesSelf(named, fn),
		c.fedToCollection(rc.obj, it),
		c.packageVar(rc),
		fn != nil && (c.sharedShape(fn) || c.sibling(fn, it)),
		wraps(t, it),
		c.picksByCase(rc.body, pos, rc.n),
		nils && nilable(t) && c.returnedUnchecked(rc.obj, it):
		return
	}
	conc := types.TypeString(t, c.qualifier)
	typ := types.ExprString(iface)
	c.report(iface, OneConcrete, fmt.Sprintf(msgOneConcrete, rc.site, typ, conc, c.returnIt(t, hidden, named, ""), c.forNil(t, typ, nils)))
}

// wraps reports whether t is a struct holding one it, the interface it is
// returned as: a decorator (a checked or counting Reader around a Reader),
// whose outermost layer is no caller's business, as io.TeeReader's is not.
// One holding two is a node of a tree (Or{Left, Right Node}), not a layer.
func wraps(t, it types.Type) bool {
	st, ok := typeUnder(deref(t)).(*types.Struct)
	if !ok {
		return false
	}
	n := 0
	for f := range st.Fields() {
		if types.Identical(f.Type(), it) {
			n++
		}
	}
	return n == 1
}

// picksByCase reports whether body returns its one type from a case of a
// switch another case of which, not the default, returns nil at pos: a
// factory that picks an implementation by kind, the other kinds refused or
// not written yet.
func (c *checker) picksByCase(body *ast.BlockStmt, pos, n int) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if _, lit := node.(*ast.FuncLit); lit || found {
			return false
		}
		sw, ok := node.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		some, none := false, false
		for _, cl := range sw.Body.List {
			cc := cl.(*ast.CaseClause)
			if cc.List == nil || len(cc.Body) == 0 {
				continue
			}
			if r, ok := cc.Body[len(cc.Body)-1].(*ast.ReturnStmt); ok && len(r.Results) == n {
				isNil := c.pass.TypesInfo.Types[r.Results[pos]].IsNil()
				some, none = some || !isNil, none || isNil
			}
		}
		found = some && none
		return !found
	})
	return found
}

// forNil is what the fix must do with the nil returned beside an error,
// when nils, once the result is t and not the interface typ: a struct has
// no nil, and a pointer's nil is not the interface's.
func (c *checker) forNil(t types.Type, typ string, nils bool) string {
	switch {
	case !nils:
		return ""
	case nilable(t):
		return fmt.Sprintf(", and test the error before passing the result on as %s, since a nil %s in it is not nil", typ, types.TypeString(t, c.qualifier))
	}
	return ", with its zero value where it returns nil now"
}

// packageVar reports whether rc is a func literal held in a package-level
// variable the package assigns elsewhere: a seam tests replace with a func
// returning a fake or nil, which a concrete result would shut out.
func (c *checker) packageVar(rc resultCtx) bool {
	v, ok := rc.obj.(*types.Var)
	if !ok || rc.fn != nil || v.Parent() != c.pass.Pkg.Scope() {
		return false
	}
	found := false
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok && as.Tok == token.ASSIGN {
				for _, l := range as.Lhs {
					if id, ok := ast.Unparen(l).(*ast.Ident); ok && c.pass.TypesInfo.Uses[id] == v {
						found = true
					}
				}
			}
			return !found
		})
	}
	return found || testAssigns(c.pass.Fset.Position(v.Pos()).Filename, v.Name())
}

// testAssigns reports whether a _test.go file beside file assigns to the
// package-level name: the test files of the package are not in the pass
// that analyzes its other files, so they are read from disk.
func testAssigns(file, name string) bool {
	tests, _ := filepath.Glob(filepath.Join(filepath.Dir(file), "*_test.go"))
	fset := token.NewFileSet()
	for _, t := range tests {
		f, err := parser.ParseFile(fset, t, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok && as.Tok == token.ASSIGN {
				found = found || slices.ContainsFunc(as.Lhs, func(l ast.Expr) bool {
					id, ok := ast.Unparen(l).(*ast.Ident)
					return ok && id.Name == name
				})
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// sharedShape reports whether two other functions of the package have fn's
// signature exactly: builders of one func type (newCompletionTestCase
// beside newJSONTestCase and newToolTestCase, each a
// func(TestDefinition) (TestCase, error)), which a table or switch picks
// among, so each must return the interface they share. A function of no
// parameters is no builder: func() Shape is every constructor's shape.
func (c *checker) sharedShape(fn *types.Func) bool {
	sig := fn.Signature()
	if sig.Recv() != nil || sig.Params().Len() == 0 {
		return false
	}
	n := 0
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		g, ok := scope.Lookup(name).(*types.Func)
		if ok && g != fn && types.Identical(g.Signature(), sig) {
			n++
		}
	}
	return n >= 2
}

// sibling reports whether another function of the package, outside its
// tests, returns it, an interface, too, and is one of a family with fn: both
// methods of one type or both functions, their names of three words or more
// and one word apart (createToolObservation and createAgentObservation,
// UserDynamicClient and UserDynamicClientSnapshot). The family answers in
// one type, and changing one alone breaks that for no caller's gain.
func (c *checker) sibling(fn *types.Func, it types.Type) bool {
	receiver := func(d *ast.FuncDecl) string { return strings.TrimSuffix(funcName(d), d.Name.Name) }
	self := c.declOf(fn)
	words := camel.Words(fn.Name())
	if self == nil || len(words) < 3 {
		return false
	}
	for g, d := range c.decls {
		other := camel.Words(g.Name())
		if d == self || len(other) < 3 || c.inTestFile(g) || receiver(d) != receiver(self) ||
			!oneWordApart(words, other) && !oneWordLonger(words, other) && !oneWordLonger(other, words) {
			continue
		}
		for v := range g.Signature().Results().Variables() {
			if types.Identical(v.Type(), it) {
				return true
			}
		}
	}
	return false
}

// oneWordLonger reports whether long is short with one word added.
func oneWordLonger(long, short []string) bool {
	if len(long) != len(short)+1 {
		return false
	}
	i := 0
	for i < len(short) && long[i] == short[i] {
		i++
	}
	return slices.Equal(long[i+1:], short[i:])
}

// updatesSelf reports whether fn returns two or more results identical to
// those of a method of named, an interface: (tea.Model, tea.Cmd) for
// tea.Model's Update, whose implementations return such a helper's call.
func updatesSelf(named *types.Named, fn *types.Func) bool {
	if named == nil || fn.Signature().Results().Len() < 2 {
		return false
	}
	it, ok := named.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for m := range it.Methods() {
		if types.Identical(m.Signature().Results(), fn.Signature().Results()) {
			return true
		}
	}
	return false
}

// fedToCollection reports whether some call of obj is an element of a
// slice, array or map of it.
func (c *checker) fedToCollection(obj types.Object, it types.Type) bool {
	fed := false
	if obj != nil {
		c.callFlows(obj, func(to types.Type, elem bool) {
			fed = fed || elem && types.Identical(to, it)
		})
	}
	return fed
}

// returnIt is the fix for returning t instead of an interface: return it,
// or, from an exported function, export it first, as an exported function
// returning an unexported type leaves callers unable to name it. Where
// the exported name is the interface's, iface, or the function ctor is
// iface's constructor (NewLeases returning Leases), the type takes its
// place: NewLeases promises a Leases, whatever the struct was called.
func (c *checker) returnIt(t types.Type, export bool, iface *types.Named, ctor string) string {
	conc := types.TypeString(t, c.qualifier)
	if !export {
		return "return " + conc
	}
	ptr := ""
	if p, ok := t.(*types.Pointer); ok {
		t, ptr = p.Elem(), "*"
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return "return " + conc
	}
	name := named.Obj().Name()
	r, size := utf8.DecodeRuneInString(name)
	exported := string(unicode.ToUpper(r)) + name[size:]
	if iface != nil && ctor == "New"+iface.Obj().Name() {
		exported = iface.Obj().Name()
	}
	scope := c.pass.Pkg.Scope()
	taken := scope.Lookup(exported)
	switch {
	case taken == nil:
		return fmt.Sprintf("export the unexported %s as %s and return %s%s", name, exported, ptr, exported)
	case iface != nil && taken == iface.Obj():
		fix := fmt.Sprintf("export the unexported %s as %s in place of the interface %s and return %s%s", name, exported, exported, ptr, exported)
		if ptr != "" {
			fix += fmt.Sprintf(", writing *%s where code names %s", exported, exported)
		}
		return fix
	case scope.Lookup("Default"+exported) == nil:
		return fmt.Sprintf("export the unexported %s as Default%s (%s is taken) and return %sDefault%s", name, exported, exported, ptr, exported)
	}
	return fmt.Sprintf("export the unexported %s under a name of its own (%s and Default%s are taken) and return it", name, exported, exported)
}

// hidesOne reports whether named is an interface of the package with one
// implementation there.
func (c *checker) hidesOne(named *types.Named) bool {
	if named == nil || named.Obj().Pkg() != c.pass.Pkg {
		return false
	}
	_, ok := c.soleImpl(named)
	return ok
}

// exportedType reports whether t, or what it points to, is an exported
// named type.
func exportedType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Exported()
}

// classify reports what t is as a result in package self, and whether a
// container holds that kind: a slice, array, map, channel, pointer, iter.Seq or iter.Seq2.
func classify(self *types.Package, t types.Type) (kind, bool) {
	switch u := types.Unalias(t).(type) {
	case *types.Pointer:
		return element(self, u.Elem())
	case *types.Slice:
		return element(self, u.Elem())
	case *types.Array:
		return element(self, u.Elem())
	case *types.Map:
		return element(self, u.Elem())
	case *types.Chan:
		return element(self, u.Elem())
	case *types.Named:
		if obj := u.Obj(); obj.Pkg() != nil && obj.Pkg().Path() == "iter" && (obj.Name() == "Seq" || obj.Name() == "Seq2") {
			out := concrete
			for a := range u.TypeArgs().Types() {
				k, _ := element(self, a)
				out = max(out, k)
			}
			return out, out != concrete
		}
		if it, ok := u.Underlying().(*types.Interface); ok {
			k := interfaceKind(it)
			if k == anyKind && u.Obj().Pkg() != self {
				// crypto.PublicKey, driver.Value: the other package names
				// the any and fixes it.
				k = concrete
			}
			if k == ifaceKind && (sealed(it) || standard(u.Obj().Pkg()) && u.Obj().Pkg() != self) {
				k = openKind
			}
			return k, false
		}
	case *types.Interface:
		return interfaceKind(u), false
	}
	return concrete, false
}

// sealed reports whether it has an unexported method, so only its own
// package can implement it: a sum type, not an abstraction.
func sealed(it *types.Interface) bool {
	for m := range it.Methods() {
		if !m.Exported() {
			return true
		}
	}
	return false
}

// standard reports whether p is in the standard library: its path's first
// element has no dot.
func standard(p *types.Package) bool {
	if p == nil {
		return false
	}
	first, _, _ := strings.Cut(p.Path(), "/")
	return !strings.Contains(first, ".")
}

func isBuiltin(info *types.Info, id *ast.Ident, name string) bool {
	b, ok := info.Uses[id].(*types.Builtin)
	return ok && b.Name() == name
}

// litDictated reports whether the func literal on top of stack (its type
// last) takes its type from where it is used: an argument, a field or an
// existing variable assigned, an element, a returned value, or a new
// variable that is itself used other than by a call. A literal defining a
// variable only called, or called where it stands, has its own type.
func (c *checker) litDictated(stack []ast.Node) bool {
	if len(stack) < 3 {
		return false
	}
	lit := stack[len(stack)-2]
	switch p := stack[len(stack)-3].(type) {
	case *ast.AssignStmt:
		if p.Tok == token.DEFINE {
			i := slices.Index(p.Rhs, ast.Expr(lit.(*ast.FuncLit)))
			return i >= 0 && i < len(p.Lhs) && c.varAsValue(p.Lhs[i])
		}
		return !allBlank(p.Lhs)
	case *ast.ValueSpec:
		i := slices.Index(p.Values, ast.Expr(lit.(*ast.FuncLit)))
		return p.Type != nil || i >= 0 && i < len(p.Names) && c.varAsValue(p.Names[i])
	case *ast.CallExpr:
		return p.Fun != lit
	case *ast.ParenExpr:
		return false
	}
	return true
}

// varAsValue reports whether the variable id defines is used other than
// as the callee of a call: passed, stored or returned, its type is fixed
// there.
func (c *checker) varAsValue(id ast.Expr) bool {
	ident, ok := id.(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := c.pass.TypesInfo.Defs[ident].(*types.Var)
	if !ok {
		return false
	}
	if c.funcVars == nil {
		c.funcVars = funcVarsAsValue(c.pass)
	}
	return c.funcVars[v]
}

// funcVarsAsValue is every local variable of func type that some
// expression uses other than as the callee of a call, or whose call's
// results a return statement hands back whole: the function returning
// them fixes their types (tea.Model's Update returning a helper's
// (tea.Model, tea.Cmd)).
func funcVarsAsValue(pass *analysis.Pass) map[*types.Var]bool {
	called := map[*ast.Ident]bool{}
	out := map[*types.Var]bool{}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
					called[id] = true
				}
			case *ast.ReturnStmt:
				if len(n.Results) != 1 {
					break
				}
				if call, ok := ast.Unparen(n.Results[0]).(*ast.CallExpr); ok {
					if id, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
						if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok {
							out[v] = true
						}
					}
				}
			}
			return true
		})
	}
	for id, obj := range pass.TypesInfo.Uses {
		if v, ok := obj.(*types.Var); ok && !called[id] && !v.IsField() {
			if _, isFunc := v.Type().Underlying().(*types.Signature); isFunc {
				out[v] = true
			}
		}
	}
	return out
}

func allBlank(es []ast.Expr) bool {
	for _, e := range es {
		if id, ok := e.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	return true
}

// usedAsValue is every function and method of the package that some
// expression uses other than as the callee of a call, in a test file only
// when tests is set.
func usedAsValue(pass *analysis.Pass, tests bool) map[*types.Func]bool {
	called := map[*ast.Ident]bool{}
	out := map[*types.Func]bool{}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				switch fun := ast.Unparen(call.Fun).(type) {
				case *ast.Ident:
					called[fun] = true
				case *ast.SelectorExpr:
					called[fun.Sel] = true
				case *ast.IndexExpr:
					called[identOf(fun.X)] = true
				case *ast.IndexListExpr:
					called[identOf(fun.X)] = true
				}
			}
			return true
		})
	}
	for id, obj := range pass.TypesInfo.Uses {
		if !tests && strings.HasSuffix(pass.Fset.Position(id.Pos()).Filename, "_test.go") {
			continue
		}
		if fn, ok := obj.(*types.Func); ok && !called[id] && fn.Pkg() == pass.Pkg {
			out[fn.Origin()] = true
		}
	}
	return out
}

// identOf is the identifier naming e, x or pkg.x.
func identOf(e ast.Expr) *ast.Ident {
	switch t := ast.Unparen(e).(type) {
	case *ast.Ident:
		return t
	case *ast.SelectorExpr:
		return t.Sel
	}
	return nil
}

func element(self *types.Package, t types.Type) (kind, bool) {
	k, _ := classify(self, t)
	return k, k != concrete
}

var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// interfaceKind is any for an empty method set, concrete for a constraint
// and for error and every interface with its Error method (an error with
// more to say, returned as error is), else an interface.
func interfaceKind(it *types.Interface) kind {
	switch {
	case !it.IsMethodSet(), types.Implements(it, errorType):
		return concrete
	case it.NumMethods() == 0:
		return anyKind
	}
	return ifaceKind
}

// dictatedMethods are methods whose signature a well-known interface
// fixes, by name, for a package that never imports the interface's:
// yaml.Marshaler is met by a type another package encodes.
var dictatedMethods = []string{"MarshalYAML"}

// dictated reports whether d is a method whose signature an interface
// fixes, this package's or one it can see: one with a method of its name
// that its receiver implements, or one of its name and signature whose
// receiver has at least half the interface's methods (a stub of a wide
// interface, used through a narrower one), or one of a generic interface's
// that its receiver has every method of. Where the interface is this
// package's, its own method is the one to read.
func (c *checker) dictated(d *ast.FuncDecl) bool {
	fn, ok := c.pass.TypesInfo.Defs[d.Name].(*types.Func)
	if !ok || d.Recv == nil {
		return false
	}
	if slices.Contains(dictatedMethods, fn.Name()) {
		return true
	}
	recv := fn.Signature().Recv().Type()
	mset := types.NewMethodSet(types.NewPointer(deref(recv)))
	for _, named := range c.interfaces() {
		it := named.Underlying().(*types.Interface)
		if !hasMethod(it, fn.Name()) {
			continue
		}
		if types.Implements(recv, it) || types.Implements(types.NewPointer(recv), it) || stubOf(mset, it, fn) {
			return true
		}
	}
	return slices.ContainsFunc(c.generic, func(named *types.Named) bool {
		return instantiates(mset, named.Underlying().(*types.Interface), fn)
	})
}

// instantiates reports whether mset has every method of it, a generic
// interface's, by name and shape, fn one of them: some instance of it is
// what fn's signature is for (Mutation[In]'s Resolve(ctx, In) (any, error)),
// and where a method's result there is no type parameter, fn's cannot differ.
func instantiates(mset *types.MethodSet, it *types.Interface, fn *types.Func) bool {
	named := false
	for m := range it.Methods() {
		sel := mset.Lookup(m.Pkg(), m.Name())
		if sel == nil {
			return false
		}
		have, want := sel.Obj().(*types.Func).Signature(), m.Signature()
		if have.Params().Len() != want.Params().Len() || have.Results().Len() != want.Results().Len() {
			return false
		}
		for i := range want.Results().Len() {
			w := want.Results().At(i).Type()
			if emptyInterface(w) && !isTypeParam(w) && !types.Identical(w, have.Results().At(i).Type()) {
				return false
			}
		}
		named = named || m.Name() == fn.Name()
	}
	return named
}

func isTypeParam(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.TypeParam)
	return ok
}

// stubOf reports whether it has a method of fn's name and signature and
// mset holds at least half of it's methods by name.
func stubOf(mset *types.MethodSet, it *types.Interface, fn *types.Func) bool {
	same, have := false, 0
	for m := range it.Methods() {
		if m.Name() == fn.Name() && types.Identical(m.Signature(), fn.Signature()) {
			same = true
		}
		if mset.Lookup(m.Pkg(), m.Name()) != nil {
			have++
		}
	}
	return same && 2*have >= it.NumMethods()
}

// namesMethod reports whether a named interface the package can see has
// a method of fn's name and signature, so fn may exist to implement it. A
// generic interface's method matches on name and arity alone.
func (c *checker) namesMethod(fn *types.Func) bool {
	sig := fn.Signature()
	for _, named := range c.interfaces() {
		for m := range named.Underlying().(*types.Interface).Methods() {
			if m.Name() == fn.Name() && types.Identical(m.Signature(), sig) {
				return true
			}
		}
	}
	for _, named := range c.generic {
		for m := range named.Underlying().(*types.Interface).Methods() {
			ms := m.Signature()
			if m.Name() == fn.Name() && ms.Params().Len() == sig.Params().Len() && ms.Results().Len() == sig.Results().Len() {
				return true
			}
		}
	}
	return false
}

func hasMethod(it *types.Interface, name string) bool {
	for m := range it.Methods() {
		if m.Name() == name {
			return true
		}
	}
	return false
}

// interfaces lists the named interfaces the package can see: its own and
// those of every package it imports, transitively.
func (c *checker) interfaces() []*types.Named {
	if c.ifaces != nil {
		return c.ifaces
	}
	c.ifaces = []*types.Named{}
	seen := map[*types.Package]bool{}
	todo := []*types.Package{c.pass.Pkg}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[p] {
			continue
		}
		seen[p] = true
		todo = append(todo, p.Imports()...)
		scope := p.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok {
				continue
			}
			if it, ok := named.Underlying().(*types.Interface); !ok || it.NumMethods() == 0 {
				continue
			}
			if named.TypeParams().Len() > 0 {
				c.generic = append(c.generic, named)
			} else {
				c.ifaces = append(c.ifaces, named)
			}
		}
	}
	return c.ifaces
}

// concreteReturns is the one concrete type every non-nil result at pos of
// body's return statements has, and whether one returns nil there. A result of interface type, or a return
// statement of another arity (a bare return, a call returning a tuple),
// makes the answer false.
func (c *checker) concreteReturns(body *ast.BlockStmt, pos, n int) (seen types.Type, nils, known bool) {
	if body == nil {
		return nil, false, false
	}
	known = true
	ast.Inspect(body, func(node ast.Node) bool {
		switch r := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(r.Results) != n {
				known = false
				return false
			}
			tv := c.pass.TypesInfo.Types[r.Results[pos]]
			switch {
			case tv.IsNil():
				nils = true
			case tv.Type == nil || types.IsInterface(tv.Type):
				known = false
			case seen == nil:
				seen = tv.Type
			case !types.Identical(seen, tv.Type):
				known = false
			}
		}
		return known
	})
	return seen, nils, known && seen != nil
}

// soleImplementation reports a New* function whose interface result,
// declared in its own package, has exactly one implementation there; it
// says whether it did.
func (c *checker) soleImplementation(d *ast.FuncDecl, iface ast.Expr) bool {
	if d.Recv != nil || !strings.HasPrefix(d.Name.Name, "New") || c.otherFiles().funcs[d.Name.Name] {
		return false
	}
	named, ok := types.Unalias(c.pass.TypesInfo.TypeOf(iface)).(*types.Named)
	if !ok || named.Obj().Pkg() != c.pass.Pkg {
		return false
	}
	impl, ok := c.soleImpl(named)
	if !ok {
		return false
	}
	if c.published(named, c.pass.TypesInfo.Defs[d.Name]) {
		return true
	}
	s, name := types.TypeString(impl, c.qualifier), named.Obj().Name()
	_, nils, _ := c.concreteReturns(d.Body, 0, d.Type.Results.NumFields())
	library := ""
	if c.importable() && named.Obj().Exported() {
		library = msgLibrary
	}
	c.report(iface, SoleImplementation, fmt.Sprintf(msgSoleImpl, d.Name.Name, name, s, c.returnIt(impl, !exportedType(impl), named, d.Name.Name), c.forNil(impl, name, nils), library))
	return true
}

// importable reports whether other modules can import the package.
func (c *checker) importable() bool {
	p := c.pass.Pkg
	return p.Name() != "main" && !slices.Contains(strings.Split(p.Path(), "/"), "internal")
}

// published reports whether named, an interface of the package, is part of
// its API beyond the constructor self, so importers program against it and
// a concrete result breaks them: something exported takes it
// (Scheduler.Schedule(j Job)), a method of another package's interface
// returns or takes it, a configuration struct has a field of it, or, in a
// package other modules can import, another exported function returns it or
// a field holds it.
func (c *checker) published(named *types.Named, self types.Object) bool {
	p := c.pass.Pkg
	if elsewhere, _ := c.namedElsewhere(inInterface + p.Path() + "." + named.Obj().Name()); elsewhere {
		return true
	}
	importable := c.importable()
	holds := func(t *types.Tuple) bool {
		for v := range t.Variables() {
			if types.Identical(v.Type(), named) {
				return true
			}
		}
		return false
	}
	if c.configured(named) {
		return true
	}
	for _, obj := range c.pass.TypesInfo.Defs {
		if obj == nil || obj == self || c.inTestFile(obj) {
			continue
		}
		switch o := obj.(type) {
		case *types.Func:
			sig := o.Signature()
			if o.Exported() && (holds(sig.Params()) || importable && holds(sig.Results())) {
				return true
			}
		case *types.Var:
			if importable && o.IsField() && types.Identical(o.Type(), named) {
				return true
			}
		}
	}
	return false
}

// configured reports whether an exported struct of the package named for
// configuration has an exported field of type named: the seam a caller puts
// its own implementation in.
func (c *checker) configured(named *types.Named) bool {
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		words := camel.Words(name)
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !tn.Exported() || !slices.Contains([]string{"Config", "Options", "Opts", "Params", "Deps", "Settings"}, words[len(words)-1]) {
			continue
		}
		st, ok := typeUnder(tn.Type()).(*types.Struct)
		if !ok {
			continue
		}
		for f := range st.Fields() {
			if f.Exported() && types.Identical(f.Type(), named) {
				return true
			}
		}
	}
	return false
}

// oneImplInterfaces reports, once at its name, each unexported interface
// the package declares (or any of package main's) that has one
// implementation, none in its test files, and a method returning another
// package-local or third-party interface: the methods implementing it are
// left alone, as the interface fixes them, so the interface is where the
// one type hides. An exported interface may be implemented by other
// packages, and one with a test fake is a seam for tests.
func (c *checker) oneImplInterfaces() {
	if !c.s.enabled(ReturnsInterface) {
		return
	}
	for _, f := range c.pass.Files {
		if ast.IsGenerated(f) || strings.HasSuffix(c.pass.Fset.Position(f.Pos()).Filename, "_test.go") {
			continue
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, spec := range g.Specs {
				c.oneImplInterface(spec.(*ast.TypeSpec))
			}
		}
	}
}

func (c *checker) oneImplInterface(ts *ast.TypeSpec) {
	tn, ok := c.pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
	if !ok || tn.IsAlias() || tn.Exported() && c.pass.Pkg.Name() != "main" {
		return
	}
	named, ok := tn.Type().(*types.Named)
	if !ok || named.TypeParams().Len() > 0 {
		return
	}
	it, ok := named.Underlying().(*types.Interface)
	if !ok {
		return
	}
	var returns []string
	for m := range it.Methods() {
		for r := range m.Signature().Results().Variables() {
			if k, _ := classify(c.pass.Pkg, r.Type()); k == ifaceKind && !slices.Contains(returns, m.Name()) {
				returns = append(returns, m.Name())
			}
		}
	}
	if len(returns) == 0 || c.asserted(named) {
		return
	}
	if impl, ok := c.soleImpl(named); ok {
		s := types.TypeString(impl, c.qualifier)
		c.report(ts.Name, ReturnsInterface, fmt.Sprintf(msgOneImplIface, ts.Name.Name, s, strings.Join(returns, ", "), s))
	}
}

// soleImpl is the one implementation of named, an interface of the
// package with methods other than an error's: the one package-level type
// of its non-test files that implements it, with no other anywhere steer
// can see (a type the build leaves out, a test double, a type converted
// to it, one elsewhere in the module; the package doc lists them).
func (c *checker) soleImpl(named *types.Named) (types.Type, bool) {
	if impl, ok := c.soles[named]; ok {
		return impl, impl != nil
	}
	if c.soles == nil {
		c.soles = map[*types.Named]types.Type{}
	}
	impl := c.findSoleImpl(named)
	c.soles[named] = impl
	return impl, impl != nil
}

func (c *checker) findSoleImpl(named *types.Named) types.Type {
	it, ok := named.Underlying().(*types.Interface)
	if !ok || it.NumMethods() == 0 || types.Implements(it, errorType) {
		return nil
	}
	var impls []types.Type
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() || c.inTestFile(tn) {
			continue
		}
		t, ok := tn.Type().(*types.Named)
		if !ok || t.TypeParams().Len() > 0 || types.IsInterface(t) {
			continue
		}
		switch {
		case types.Implements(t, it):
			impls = append(impls, t)
		case types.Implements(types.NewPointer(t), it):
			impls = append(impls, types.NewPointer(t))
		}
	}
	if len(impls) != 1 {
		return nil
	}
	impl, name := impls[0], named.Obj().Name()
	switch {
	case c.otherFiles().implements(it, name, impl),
		c.testFiles().implements(it, name, impl),
		c.testFiles().setsField(c.fieldsOf(named)),
		slices.ContainsFunc(c.converted(named), func(t types.Type) bool { return !types.Identical(deref(t), deref(impl)) }),
		named.Obj().Exported() && c.implementedElsewhere(named):
		return nil
	}
	return impl
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// fieldsOf names the fields of the package's struct types that hold
// named.
func (c *checker) fieldsOf(named *types.Named) []string {
	var out []string
	scope := c.pass.Pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || c.inTestFile(tn) {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for f := range st.Fields() {
			if types.Identical(f.Type(), named) {
				out = append(out, f.Name())
			}
		}
	}
	return out
}

// qualifier names another package's type by its package name, as source
// does.
func (c *checker) qualifier(p *types.Package) string {
	if p == c.pass.Pkg {
		return ""
	}
	return p.Name()
}

func (c *checker) inTestFile(obj types.Object) bool {
	return strings.HasSuffix(c.pass.Fset.Position(obj.Pos()).Filename, "_test.go")
}

// label names the innermost declaration on stack: F, T.M, T.field, I.M,
// F.param, F.func for a literal; an unnamed parameter or result by position,
// F.param0 or F.result0.
func label(stack []ast.Node) string {
	var parts []string
	for i, n := range stack {
		switch n := n.(type) {
		case *ast.FuncDecl:
			parts = append(parts, funcName(n))
		case *ast.TypeSpec:
			parts = append(parts, n.Name.Name)
		case *ast.ValueSpec:
			parts = append(parts, specName(n, stack[i+1]))
		case *ast.Field:
			if name := fieldName(n, stack[:i]); name != "" {
				parts = append(parts, name)
			}
		case *ast.FuncLit:
			parts = append(parts, "func")
		}
	}
	return strings.Join(parts, ".")
}

// funcName is F, or T.M for a method.
func funcName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return d.Name.Name
	}
	e := d.Recv.List[0].Type
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
			continue
		case *ast.ParenExpr:
			e = t.X
			continue
		case *ast.IndexExpr:
			e = t.X
			continue
		case *ast.IndexListExpr:
			e = t.X
			continue
		case *ast.Ident:
			return t.Name + "." + d.Name.Name
		}
		return d.Name.Name
	}
}

// specName is the name of vs that value initialises, or all its names when
// value is the shared type.
func specName(vs *ast.ValueSpec, value ast.Node) string {
	for j, v := range vs.Values {
		if v == value && j < len(vs.Names) {
			return vs.Names[j].Name
		}
	}
	names := make([]string, len(vs.Names))
	for j, n := range vs.Names {
		names[j] = n.Name
	}
	return strings.Join(names, ",")
}

// fieldName is f's names, or, unnamed in a func's parameters or results,
// its role and position there; "" for an embedded field.
func fieldName(f *ast.Field, outer []ast.Node) string {
	if len(f.Names) > 0 {
		names := make([]string, len(f.Names))
		for j, n := range f.Names {
			names[j] = n.Name
		}
		return strings.Join(names, ",")
	}
	if len(outer) < 2 {
		return ""
	}
	fl, ok1 := outer[len(outer)-1].(*ast.FieldList)
	ft, ok2 := outer[len(outer)-2].(*ast.FuncType)
	if !ok1 || !ok2 {
		return ""
	}
	role := "param"
	if fl == ft.Results {
		role = "result"
	}
	pos := 0
	for _, g := range fl.List {
		if g == f {
			break
		}
		pos += max(1, len(g.Names))
	}
	return role + strconv.Itoa(pos)
}
