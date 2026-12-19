package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// maxHelperStmts is the most statements an accessor or setter holds: one
// that reads or writes a context value and does a little around it.
const maxHelperStmts = 8

// keyKind sorts a context key by whether it is safe to share.
type keyKind int

const (
	// ownKey is of a named type no other package can make: unexported, or
	// declared in another package.
	ownKey keyKind = iota
	// basicKey is of a built-in or unnamed type, so it collides with any
	// other package's key of that type and value.
	basicKey
	// exportedKey is of an exported named type declared in this package.
	exportedKey
	// foreignKey is of a named type another module declares: its owner
	// documents how to set and read it.
	foreignKey
)

// keyInfo is what classifyKey learns about a context key.
type keyInfo struct {
	kind keyKind
	// typ is the type the key was judged by, as this package writes it.
	typ string
	// where says where an accessor or setter for the key belongs.
	where string
	// named is the key's named type, or nil.
	named *types.TypeName
}

// classifyKey sorts key by its type. A key of another package of this
// module gets its accessor beside its declaration, where every package
// can share it; one of another module, in this package. The declaration
// is the key's constant or variable when it has one: a key of type
// caddy.CtxKey declared in this package gets its setter here, as one in
// package caddy would take this package's types and import it back.
func classifyKey(pass *analysis.Pass, key ast.Expr) keyInfo {
	t := types.Unalias(pass.TypesInfo.TypeOf(key))
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	k := keyInfo{kind: ownKey, typ: types.TypeString(t, types.RelativeTo(pass.Pkg)), where: "beside the key's declaration"}
	n, ok := t.(*types.Named)
	switch {
	case types.IsInterface(t):
		// A key typed any is one forwarded from a caller: its own type,
		// not this one, decides whether it collides.
	case !ok || n.Obj().Pkg() == nil:
		k.kind = basicKey
	case n.Obj().Pkg() == pass.Pkg && n.Obj().Exported():
		k.kind, k.named = exportedKey, n.Obj()
	case n.Obj().Pkg() == pass.Pkg:
	case modrel.Owns(pass, n.Obj().Pkg()):
		decl := n.Obj().Pkg()
		if obj := keyDecl(pass, key); obj != nil {
			decl = obj.Pkg()
		}
		if decl != pass.Pkg {
			k.where = "beside the key's declaration, in package " + decl.Name() + ", so every package that reads it calls one"
		}
	default:
		k.kind, k.where = foreignKey, "in this package"
	}
	return k
}

// keyUses counts the reads and writes of one context key in the files
// ctxthread checks.
type keyUses struct{ reads, writes int }

// contextKeyUses maps each context key files use, by its declaration, to
// how often they read and write it.
func contextKeyUses(pass *analysis.Pass, files []*ast.File) map[types.Object]*keyUses {
	out := map[types.Object]*keyUses{}
	of := func(key ast.Expr) *keyUses {
		id := keyIdentity(pass, key)
		if out[id] == nil {
			out[id] = &keyUses{}
		}
		return out[id]
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			switch {
			case !ok:
			case isContextFunc(pass, call, "WithValue") && len(call.Args) == 3:
				of(call.Args[1]).writes++
			case isContextValue(pass, call) && len(call.Args) == 1:
				of(call.Args[0]).reads++
			}
			return true
		})
	}
	return out
}

// keyIdentity is the declaration a context key is told by: its constant or
// variable, else its named type, or nil.
func keyIdentity(pass *analysis.Pass, key ast.Expr) types.Object {
	if obj := keyDecl(pass, key); obj != nil {
		return obj
	}
	t := types.Unalias(pass.TypesInfo.TypeOf(key))
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj()
	}
	return nil
}

// besideKey reports whether a call with key is the key's one use of its
// kind (n of them in the package) and sits in the file that declares it: a
// helper for one call beside the key would spread nothing less.
func besideKey(pass *analysis.Pass, call *ast.CallExpr, key ast.Expr, n int) bool {
	id := keyIdentity(pass, key)
	return n == 1 && id != nil && id.Pkg() == pass.Pkg && pass.Fset.File(id.Pos()) == pass.Fset.File(call.Pos())
}

// checkValue checks call, a ctx.Value call enclosed by stack.
func checkValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, st *state) {
	key := call.Args[0]
	recv := "ctx"
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		recv = types.ExprString(sel.X)
	}
	what := recv + ".Value(" + types.ExprString(key) + ")"
	k := classifyKey(pass, key)
	switch {
	case k.kind == basicKey:
		reportBasicKey(pass, call, key, what, k.typ, st)
	case !helper(pass, stack, nil) && !tableOnly(pass, stack, call) && !besideKey(pass, call, key, st.keyUses[keyIdentity(pass, key)].reads):
		fix := "add a small func " + k.where + " that does the read (xFromContext(ctx) (T, bool)) and call it"
		if f := returning(st.helpersOf(pass, key).accessors, assertedType(pass, stack)); f != "" {
			fix = "call " + f + ", the accessor this package already has for it"
		}
		report(pass, call, ValueOutsideAccessor, what+" outside an accessor spreads the key and its type assertion: "+fix)
	case k.kind == exportedKey:
		reportExportedKey(pass, call, k, st)
	}
}

// assertedType is the type the read atop stack is asserted to, or nil.
func assertedType(pass *analysis.Pass, stack []ast.Node) types.Type {
	if a, ok := stack[len(stack)-2].(*ast.TypeAssertExpr); ok && a.Type != nil {
		return pass.TypesInfo.TypeOf(a.Type)
	}
	return nil
}

// checkWithValue checks call, a context.WithValue call enclosed by stack.
func checkWithValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, st *state) {
	if reflectOnly(pass, stack) {
		return
	}
	key := call.Args[1]
	what := "context.WithValue(..., " + types.ExprString(key) + ", ...)"
	k := classifyKey(pass, key)
	switch {
	case k.kind == basicKey:
		reportBasicKey(pass, call, key, what, k.typ, st)
	case k.kind == foreignKey:
		// Another module's key, set as its owner documents (an SDK's
		// auth key): a setter around the one call would add nothing.
	case !helper(pass, stack, pass.TypesInfo.TypeOf(call)) && !besideKey(pass, call, key, st.keyUses[keyIdentity(pass, key)].writes):
		fix := "add a small func " + k.where + " (withX(ctx, v) context.Context) and call it"
		if f := taking(st.helpersOf(pass, key).setters, pass.TypesInfo.TypeOf(call.Args[2])); f != "" {
			fix = "call " + f + ", the setter this package already has for it"
		}
		report(pass, call, WithValueOutsideSetter, "context.WithValue outside a setter spreads the key and its value's type: "+fix+". A value the callee needs to do its job is a parameter, not a context value")
	case k.kind == exportedKey:
		reportExportedKey(pass, call, k, st)
	}
}

// reportBasicKey reports a key of a built-in type. A key declared as a
// package-level constant or variable is reported once, at its declaration
// when it is in this package, else at its first use: the fix is to the
// declaration, not to each use. A literal key is reported where it is.
func reportBasicKey(pass *analysis.Pass, call *ast.CallExpr, key ast.Expr, what, typ string, st *state) {
	existing := existingKeyType(pass)
	const collides = ", which collides with any other package's key of that type and value (SA1029): "
	obj := keyDecl(pass, key)
	if obj == nil {
		fix := unexportedKeyFix
		if existing != "" {
			fix = "use the key type " + existing + " the code already has" + together
		}
		report(pass, call, BasicKey, what+" uses a key of type "+typ+collides+fix)
		return
	}
	if st.keys[obj] {
		return
	}
	st.keys[obj] = true
	pos := call.Pos()
	if obj.Pkg() == pass.Pkg && !strings.HasSuffix(pass.Fset.File(obj.Pos()).Name(), "_test.go") {
		pos = obj.Pos()
	}
	msg := obj.Name() + " is a context key of type " + typ + collides
	raw := rawKeyFix(obj, st.keyUses[obj])
	switch {
	case raw != "":
		msg += raw
	case existing != "":
		msg += "give it the key type " + existing + " the code already has (const " + obj.Name() + " " + existing + " = ...), so every use keeps working"
	case obj.Exported() && importable(pass):
		msg += "give it a named key type (type CtxKey string) and keep it exported, as other modules can import this package and use it"
	case obj.Exported():
		msg += "give it a named key type (type CtxKey string) and keep it exported so other packages can still use it, or unexport it behind an exported setter and accessor"
	default:
		msg += unexportedKeyFix
	}
	pass.Report(analysis.Diagnostic{Pos: pos, Category: BasicKey, Message: BasicKey + ": " + msg})
}

const unexportedKeyFix = "declare an unexported key type (type ctxKey struct{}) and use it; if other packages must set the value, export a setter (WithX(ctx, v) context.Context) instead of sharing the raw key" + together

// together warns that the type of a key is part of it: a read by the old
// type finds nothing written by the new one, and no compiler says so.
const together = ". Switch every WithValue and Value of this key in the same change, as a key of another type no longer matches"

// rawKeyFix is the fix for an unexported key the package only reads, or only
// writes, or "" for any other: the code at the other end passes the raw
// value, maybe from another module, and a key of a new type alone would
// drop what it sets, or what it reads, without an error.
func rawKeyFix(obj types.Object, u *keyUses) string {
	if obj.Exported() || u.reads > 0 && u.writes > 0 {
		return ""
	}
	raw := "the raw value"
	if c, ok := obj.(*types.Const); ok {
		raw = "the raw " + c.Val().String()
	}
	if u.writes == 0 {
		return "nothing in this package sets it, so whatever does passes " + raw + ", maybe from outside this module. Add an unexported key type " +
			"(type ctxKey struct{}) with an exported setter (WithX(ctx, v) context.Context), read the new key first, and keep falling back to " + raw +
			" until every setter calls WithX: a new key type alone drops what they set, with no error"
	}
	return "nothing in this package reads it, so whatever does passes " + raw + ", maybe from outside this module. Add an unexported key type " +
		"(type ctxKey struct{}) with an exported accessor (XFromContext(ctx)), and set both keys until every reader calls XFromContext: " +
		"a new key type alone hides the value from them, with no error"
}

// keyDecl returns the package-level constant or variable key names, or nil
// for a literal or a local.
func keyDecl(pass *analysis.Pass, key ast.Expr) types.Object {
	var id *ast.Ident
	switch k := ast.Unparen(key).(type) {
	case *ast.Ident:
		id = k
	case *ast.SelectorExpr:
		id = k.Sel
	default:
		return nil
	}
	obj := pass.TypesInfo.Uses[id]
	switch obj.(type) {
	case *types.Const, *types.Var:
		if obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() {
			return obj
		}
	}
	return nil
}

// existingKeyType returns a context key type the code already has, named
// ...CtxKey or ...ContextKey, in this package or exported by one it imports,
// or "".
func existingKeyType(pass *analysis.Pass) string {
	qual := func(p *types.Package) string {
		if p == pass.Pkg {
			return ""
		}
		return p.Name()
	}
	for _, pkg := range append([]*types.Package{pass.Pkg}, pass.Pkg.Imports()...) {
		scope := pkg.Scope()
		for _, n := range scope.Names() {
			tn, ok := scope.Lookup(n).(*types.TypeName)
			if !ok || tn.IsAlias() || pkg != pass.Pkg && !tn.Exported() || types.IsInterface(tn.Type()) {
				continue
			}
			l := strings.ToLower(n)
			if strings.HasSuffix(l, "ctxkey") || strings.HasSuffix(l, "contextkey") {
				return types.TypeString(tn.Type(), qual)
			}
		}
	}
	return ""
}

// reportExportedKey reports an exported key type used in an accessor or
// setter, once per type: at its declaration when this package's non-test
// files hold it, else at call. The fix, unexporting it, is to the type.
func reportExportedKey(pass *analysis.Pass, call *ast.CallExpr, k keyInfo, st *state) {
	if st.keys[k.named] {
		return
	}
	st.keys[k.named] = true
	pos := call.Pos()
	if !strings.HasSuffix(pass.Fset.File(k.named.Pos()).Name(), "_test.go") {
		pos = k.named.Pos()
	}
	msg := k.typ + " is an exported context key type, so any package can read or overwrite its value: "
	has := st.helpers[k.named]
	if has == nil {
		has = &helperNames{}
	}
	const move = ", and move any use of the key in another package to them (export them if one needs them)"
	switch {
	case len(has.setters) > 0 && len(has.accessors) > 0:
		msg += "make " + has.setters[0].name + " and " + has.accessors[0].name + ", which already set and read it, the only way in" + move
	case len(has.setters) > 0:
		msg += "add an accessor (XFromContext) beside " + has.setters[0].name + ", which already sets it, make the two the only way in" + move
	case len(has.accessors) > 0:
		msg += "add a setter (WithX) beside " + has.accessors[0].name + ", which already reads it, make the two the only way in" + move
	default:
		msg += "make an exported setter and accessor (WithX, XFromContext) the only way in, and move any use in another package to them"
	}
	if importable(pass) {
		msg += ". Other modules can import this package, so mark the type Deprecated:, pointing at the two, and unexport it only when you know no code outside this module uses it"
	} else {
		msg += ", then unexport the key type"
	}
	pass.Report(analysis.Diagnostic{Pos: pos, Category: ExportedKey, Message: ExportedKey + ": " + msg})
}

// helper reports whether the innermost function in stack is small and
// shaped as an accessor or, given ctxType (context.Context), a setter. An
// accessor is a func declaration with results, or whose whole body is one
// statement (if v, ok := ctx.Value(k).(T); ok { use(v) }), or a function
// literal with results bound to a local name. A setter is a func
// declaration whose results include a context or a request.
func helper(pass *analysis.Pass, stack []ast.Node, ctxType types.Type) bool {
	i := innermostFunc(stack)
	if i < 0 {
		return false
	}
	if lit, ok := stack[i].(*ast.FuncLit); ok {
		return ctxType == nil && lit.Type.Results != nil && countStmts(lit.Body) <= maxHelperStmts && boundToName(stack[i-1], lit)
	}
	decl, ok := stack[i].(*ast.FuncDecl)
	if !ok || decl.Body == nil || countStmts(decl.Body) > maxHelperStmts {
		return false
	}
	if ctxType == nil {
		return decl.Type.Results != nil || len(decl.Body.List) == 1
	}
	if decl.Type.Results == nil {
		return false
	}
	for _, field := range decl.Type.Results.List {
		if t := pass.TypesInfo.TypeOf(field.Type); implements(t, ctxType) || isRequest(t) {
			return true
		}
	}
	return false
}

// boundToName reports whether lit is assigned to a variable by parent, as
// `fromCtx := func(ctx context.Context) T { ... }` is.
func boundToName(parent ast.Node, lit *ast.FuncLit) bool {
	switch p := parent.(type) {
	case *ast.AssignStmt:
		return slices.Contains(p.Rhs, ast.Expr(lit))
	case *ast.ValueSpec:
		return slices.Contains(p.Values, ast.Expr(lit))
	}
	return false
}

// countStmts counts the statements in body, blocks aside, not descending
// into function literals.
func countStmts(body *ast.BlockStmt) int {
	n := 0
	ast.Inspect(body, func(x ast.Node) bool {
		switch x.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt:
		case ast.Stmt:
			n++
		}
		return true
	})
	return n
}
