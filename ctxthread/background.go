package ctxthread

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// backgroundCase returns the check and message for call, a
// context.Background or context.TODO call enclosed by stack, or "" for
// none: the fix depends on what the code around it already has.
func backgroundCase(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node) (check, msg string) {
	name := "context." + typeutil.Callee(pass.TypesInfo, call).Name()
	fn := innermostFunc(stack)
	if fn < 0 {
		return BackgroundGlobal, name + " in a package-level variable makes a context at import, which no caller can cancel: delete the variable and take ctx as the first parameter where it is used"
	}
	if v, ok := nilFallback(pass, stack); ok {
		return BackgroundNilFallback, name + " replaces a nil " + v + ": the context package says never to pass a nil Context, so drop the fallback and require a ctx from the caller"
	}
	if decl, ok := stack[fn].(*ast.FuncDecl); ok {
		if inner, ok := wrapped(pass, decl, call); ok {
			if deprecated(decl.Doc) {
				return "", ""
			}
			f := decl.Name.Name
			msg := f + " only calls " + inner + " with " + name + ": two names for one function. Have callers pass their ctx to " + inner + " and delete " + f
			if decl.Name.IsExported() {
				msg += ", or mark " + f + " Deprecated: if it must stay for compatibility"
			}
			return BackgroundWrapper, msg
		}
	}
	ctxType := pass.TypesInfo.TypeOf(call)
	if v := visibleVar(pass, call.Pos(), stack, func(t types.Type) bool { return implements(t, ctxType) }); v != "" {
		return BackgroundInScope, inScope(name, v)
	}
	if v := visibleVar(pass, call.Pos(), stack, isRequest); v != "" {
		return BackgroundInScope, inScope(name, v+".Context()")
	}
	if v, ok := param(pass, stack, isCobraCommand, "cmd"); ok {
		return BackgroundCobra, name + " inside a cobra command: use " + v + ".Context(), the context the root command was run with, so a signal cancels the work (run the root with ExecuteContext and signal.NotifyContext)"
	}
	if v, ok := param(pass, stack, isTestingTB, "t"); ok {
		return BackgroundTest, name + " in a test helper: use " + v + ".Context(), which is cancelled when the test ends"
	}
	if d, ok := stack[outermostFunc(stack)].(*ast.FuncDecl); ok && d.Recv == nil && d.Name.Name == "init" {
		return BackgroundInit, name + " in init: init runs on import with no caller to cancel or bound its work, so I/O does not belong there. Move the work to a function that takes ctx and call it from main or a constructor"
	}
	return Background, name + " creates a context from nothing: take ctx as the first parameter from the caller"
}

func inScope(name, ctx string) string {
	return name + " ignores " + ctx + ", a context already in scope: pass " + ctx + ", or context.WithoutCancel(" + ctx + ") for work that must outlive it"
}

// innermostFunc returns the index in stack of the innermost FuncDecl or
// FuncLit, or -1.
func innermostFunc(stack []ast.Node) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if funcType(stack[i]) != nil {
			return i
		}
	}
	return -1
}

// outermostFunc returns the index in stack of the outermost FuncDecl or
// FuncLit, or -1.
func outermostFunc(stack []ast.Node) int {
	return slices.IndexFunc(stack, func(n ast.Node) bool { return funcType(n) != nil })
}

// funcType returns the type of n, a FuncDecl or FuncLit, or nil.
func funcType(n ast.Node) *ast.FuncType {
	switch f := n.(type) {
	case *ast.FuncDecl:
		return f.Type
	case *ast.FuncLit:
		return f.Type
	}
	return nil
}

// nilFallback reports whether the call atop stack is the whole right side
// of `x = ...` in the body of `if x == nil`, and returns x.
func nilFallback(pass *analysis.Pass, stack []ast.Node) (string, bool) {
	n := len(stack)
	if n < 4 {
		return "", false
	}
	assign, ok := stack[n-2].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return "", false
	}
	ifs, ok := stack[n-4].(*ast.IfStmt)
	if !ok || ifs.Body != stack[n-3] {
		return "", false
	}
	cond, ok := ifs.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.EQL {
		return "", false
	}
	x := types.ExprString(assign.Lhs[0])
	for _, pair := range [][2]ast.Expr{{cond.X, cond.Y}, {cond.Y, cond.X}} {
		if pass.TypesInfo.Types[pair[1]].IsNil() && types.ExprString(pair[0]) == x {
			return x, true
		}
	}
	return "", false
}

// wrapped returns the function decl calls when its body is only a call to
// a context variant of itself (F calls FContext, FCtx or FWithContext) with
// call as an argument: the database/sql shape of Query and QueryContext.
func wrapped(pass *analysis.Pass, decl *ast.FuncDecl, call *ast.CallExpr) (string, bool) {
	if decl.Body == nil || len(decl.Body.List) != 1 {
		return "", false
	}
	var expr ast.Expr
	switch s := decl.Body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(s.Results) == 1 {
			expr = s.Results[0]
		}
	case *ast.ExprStmt:
		expr = s.X
	}
	outer, ok := expr.(*ast.CallExpr)
	if !ok || !slices.Contains(outer.Args, ast.Expr(call)) {
		return "", false
	}
	fn := typeutil.Callee(pass.TypesInfo, outer)
	if fn == nil {
		return "", false
	}
	for _, suffix := range []string{"Context", "Ctx", "WithContext"} {
		if fn.Name() == decl.Name.Name+suffix {
			return fn.Name(), true
		}
	}
	return "", false
}

// deprecated reports whether doc has a paragraph starting "Deprecated:".
func deprecated(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for line := range strings.SplitSeq(doc.Text(), "\n") {
		if strings.HasPrefix(line, "Deprecated:") {
			return true
		}
	}
	return false
}

// visibleVar returns the name of the innermost local variable visible at
// pos whose type satisfies want, or "". The named results of the
// functions in stack do not count: they hold nothing yet.
func visibleVar(pass *analysis.Pass, pos token.Pos, stack []ast.Node, want func(types.Type) bool) string {
	results := map[types.Object]bool{}
	for _, n := range stack {
		if ft := funcType(n); ft != nil && ft.Results != nil {
			for _, field := range ft.Results.List {
				for _, id := range field.Names {
					results[pass.TypesInfo.Defs[id]] = true
				}
			}
		}
	}
	pkg := pass.Pkg.Scope()
	inner := pkg.Innermost(pos)
	for s := inner; s != nil && s != pkg; s = s.Parent() {
		for _, name := range s.Names() {
			_, obj := inner.LookupParent(name, pos)
			if v, ok := obj.(*types.Var); ok && v.Parent() == s && !results[v] && want(v.Type()) {
				return name
			}
		}
	}
	return ""
}

// param returns the name of the innermost parameter, of the functions in
// stack, whose type satisfies want, or conventional when it has none.
func param(pass *analysis.Pass, stack []ast.Node, want func(types.Type) bool, conventional string) (string, bool) {
	for i := len(stack) - 1; i >= 0; i-- {
		ft := funcType(stack[i])
		if ft == nil {
			continue
		}
		for _, field := range ft.Params.List {
			if !want(pass.TypesInfo.TypeOf(field.Type)) {
				continue
			}
			for _, id := range field.Names {
				if id.Name != "_" {
					return id.Name, true
				}
			}
			return conventional, true
		}
	}
	return "", false
}

// implements reports whether t implements iface, an interface type.
func implements(t, iface types.Type) bool {
	i, ok := iface.Underlying().(*types.Interface)
	return ok && t != nil && types.Implements(t, i)
}

func isRequest(t types.Type) bool { return pointsTo(t, "net/http", "Request") }

func isCobraCommand(t types.Type) bool { return pointsTo(t, "github.com/spf13/cobra", "Command") }

func isTestingTB(t types.Type) bool {
	return namedIn(t, "testing", "TB") || pointsTo(t, "testing", "T") || pointsTo(t, "testing", "B") ||
		pointsTo(t, "testing", "F")
}

// pointsTo reports whether t is a pointer to the named type path.name.
func pointsTo(t types.Type, path, name string) bool {
	p, ok := types.Unalias(t).(*types.Pointer)
	return ok && namedIn(p.Elem(), path, name)
}

// namedIn reports whether t is the named type path.name.
func namedIn(t types.Type, path, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == path && obj.Name() == name
}
