package ctxthread

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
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
)

// classifyKey returns key's kind, the type it was judged by, and where an
// accessor or setter for it belongs.
func classifyKey(pass *analysis.Pass, key ast.Expr) (keyKind, string, string) {
	t := types.Unalias(pass.TypesInfo.TypeOf(key))
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	text := types.TypeString(t, types.RelativeTo(pass.Pkg))
	if types.IsInterface(t) {
		// A key typed any is one forwarded from a caller: its own type,
		// not this one, decides whether it collides.
		return ownKey, text, "beside the key's declaration"
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return basicKey, text, "beside the key's declaration"
	}
	if n.Obj().Pkg() != pass.Pkg {
		return ownKey, text, "in this package"
	}
	if n.Obj().Exported() {
		return exportedKey, text, "beside the key's declaration"
	}
	return ownKey, text, "beside the key's declaration"
}

// checkValue checks call, a ctx.Value call enclosed by stack.
func checkValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, keys map[types.Object]bool) {
	key := call.Args[0]
	recv := "ctx"
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		recv = types.ExprString(sel.X)
	}
	what := recv + ".Value(" + types.ExprString(key) + ")"
	kind, typ, where := classifyKey(pass, key)
	switch {
	case kind == basicKey:
		reportBasicKey(pass, call, key, what, typ, keys)
	case !helper(pass, stack, nil):
		report(pass, call, ValueOutsideAccessor, what+" outside an accessor spreads the key and its type assertion: add a small func "+where+" that does the read (xFromContext(ctx) (T, bool)) and call it")
	case kind == exportedKey:
		report(pass, call, ExportedKey, exportedKeyMsg(what, typ, "read through an accessor"))
	}
}

// checkWithValue checks call, a context.WithValue call enclosed by stack.
func checkWithValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, keys map[types.Object]bool) {
	if reflectOnly(pass, stack) {
		return
	}
	key := call.Args[1]
	what := "context.WithValue(..., " + types.ExprString(key) + ", ...)"
	kind, typ, where := classifyKey(pass, key)
	switch {
	case kind == basicKey:
		reportBasicKey(pass, call, key, what, typ, keys)
	case !helper(pass, stack, pass.TypesInfo.TypeOf(call)):
		report(pass, call, WithValueOutsideSetter, "context.WithValue outside a setter spreads the key and its value's type: add a small func "+where+" (withX(ctx, v) context.Context) and call it. A value the callee needs to do its job is a parameter, not a context value")
	case kind == exportedKey:
		report(pass, call, ExportedKey, exportedKeyMsg(what, typ, "written through a setter"))
	}
}

// reportBasicKey reports a key of a built-in type. A key declared as a
// package-level constant or variable is reported once, at its declaration
// when it is in this package, else at its first use: the fix is to the
// declaration, not to each use. A literal key is reported where it is.
func reportBasicKey(pass *analysis.Pass, call *ast.CallExpr, key ast.Expr, what, typ string, seen map[types.Object]bool) {
	existing := existingKeyType(pass)
	const collides = ", which collides with any other package's key of that type and value (SA1029): "
	obj := keyDecl(pass, key)
	if obj == nil {
		fix := unexportedKeyFix
		if existing != "" {
			fix = "use the key type " + existing + " the code already has"
		}
		report(pass, call, BasicKey, what+" uses a key of type "+typ+collides+fix)
		return
	}
	if seen[obj] {
		return
	}
	seen[obj] = true
	pos := call.Pos()
	if obj.Pkg() == pass.Pkg && !strings.HasSuffix(pass.Fset.File(obj.Pos()).Name(), "_test.go") {
		pos = obj.Pos()
	}
	msg := obj.Name() + " is a context key of type " + typ + collides
	switch {
	case existing != "":
		msg += "give it the key type " + existing + " the code already has (const " + obj.Name() + " " + existing + " = ...), so every use keeps working"
	case obj.Exported():
		msg += "give it a named key type (type CtxKey string) and keep it exported so other packages can still use it, or unexport it behind an exported setter and accessor"
	default:
		msg += unexportedKeyFix
	}
	pass.Report(analysis.Diagnostic{Pos: pos, Category: BasicKey, Message: BasicKey + ": " + msg})
}

const unexportedKeyFix = "declare an unexported key type (type ctxKey struct{}) and use it; if other packages must set the value, export a setter (WithX(ctx, v) context.Context) instead of sharing the raw key"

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

func exportedKeyMsg(what, typ, how string) string {
	return what + " is " + how + ", but the key type " + typ + " is exported, so any package can read or overwrite the value around it: unexport the key type and keep the accessor and setter as the only way in"
}

// helper reports whether the innermost function in stack is a small
// FuncDecl with results: an accessor or, given ctxType (context.Context),
// a setter, whose results include a context or a request.
func helper(pass *analysis.Pass, stack []ast.Node, ctxType types.Type) bool {
	i := innermostFunc(stack)
	if i < 0 {
		return false
	}
	decl, ok := stack[i].(*ast.FuncDecl)
	if !ok || decl.Body == nil || decl.Type.Results == nil || countStmts(decl.Body) > maxHelperStmts {
		return false
	}
	if ctxType == nil {
		return true
	}
	for _, field := range decl.Type.Results.List {
		if t := pass.TypesInfo.TypeOf(field.Type); implements(t, ctxType) || isRequest(t) {
			return true
		}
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
