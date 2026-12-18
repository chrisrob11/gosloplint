package ctxthread

import (
	"go/ast"
	"go/types"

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
func checkValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node) {
	key := call.Args[0]
	recv := "ctx"
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		recv = types.ExprString(sel.X)
	}
	what := recv + ".Value(" + types.ExprString(key) + ")"
	kind, typ, where := classifyKey(pass, key)
	switch {
	case kind == basicKey:
		report(pass, call, BasicKey, basicKeyMsg(what, typ))
	case !helper(pass, stack, nil):
		report(pass, call, ValueOutsideAccessor, what+" outside an accessor spreads the key and its type assertion: add a small func "+where+" that does the read (xFromContext(ctx) (T, bool)) and call it")
	case kind == exportedKey:
		report(pass, call, ExportedKey, exportedKeyMsg(what, typ, "read through an accessor"))
	}
}

// checkWithValue checks call, a context.WithValue call enclosed by stack.
func checkWithValue(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node) {
	key := call.Args[1]
	what := "context.WithValue(..., " + types.ExprString(key) + ", ...)"
	kind, typ, where := classifyKey(pass, key)
	switch {
	case kind == basicKey:
		report(pass, call, BasicKey, basicKeyMsg(what, typ))
	case !helper(pass, stack, pass.TypesInfo.TypeOf(call)):
		report(pass, call, WithValueOutsideSetter, "context.WithValue outside a setter spreads the key and its value's type: add a small func "+where+" (withX(ctx, v) context.Context) and call it. A value the callee needs to do its job is a parameter, not a context value")
	case kind == exportedKey:
		report(pass, call, ExportedKey, exportedKeyMsg(what, typ, "written through a setter"))
	}
}

func basicKeyMsg(what, typ string) string {
	return what + " uses a key of type " + typ + ", which collides with any other package's key of that type and value (SA1029): declare an unexported key type (type ctxKey struct{}) and use it"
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
