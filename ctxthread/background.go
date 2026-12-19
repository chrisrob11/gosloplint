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
func backgroundCase(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, st *state) (check, msg string) {
	name := "context." + typeutil.Callee(pass.TypesInfo, call).Name()
	if inCleanup(pass, stack) || boundsShutdown(pass, stack) {
		return "", ""
	}
	fn := innermostFunc(stack)
	if fn < 0 {
		switch {
		case reflectOnly(pass, stack) || sentinelDecl(pass, stack, st.sentinels):
			return "", ""
		case lifetimeRoot(pass, stack):
			return BackgroundGlobal, name + " in a package-level variable" + lifetimeFix
		}
		return BackgroundGlobal, name + " in a package-level variable makes a context at import, which no caller can cancel: delete the variable and take ctx as the first parameter where it is used"
	}
	ctxType := pass.TypesInfo.TypeOf(call)
	if x, ok := nilGuarded(pass, stack, ctxType); ok {
		if optionalContext(pass, stack, x) || !isParam(pass, stack, x) {
			return "", ""
		}
		return BackgroundNilFallback, name + " replaces a nil " + types.ExprString(x) + ": the context package says never to pass a nil Context, so drop the fallback and require a ctx from the caller"
	}
	if fieldReported(pass, stack, st.fieldReported) || bridged(pass, stack) {
		return "", ""
	}
	if decl, ok := stack[fn].(*ast.FuncDecl); ok {
		if inner, ok := wrapped(pass, decl, call); ok {
			if deprecated(decl.Doc) || satisfiesInterface(pass, decl) || callersLackContext(pass, decl, ctxType, st.files) {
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
	if p, ok := callbackParam(pass, stack, ctxType); ok {
		if p == "_" {
			return BackgroundInScope, name + " ignores the context this callback is given: name its context parameter (now _) and use it, since the callback may run after the call that set it up returns, when that call's ctx is done"
		}
		return BackgroundInScope, name + " ignores " + p + ", the context this callback is given: use " + p + ", since the callback may run after the call that set it up returns, when that call's ctx is done"
	}
	why := outlives(pass, stack)
	threaded := func(v *types.Var) bool { return implements(v.Type(), ctxType) && !rootedLocal(pass, stack, v) }
	if v := visibleVar(pass, call.Pos(), stack, threaded); v != "" {
		return BackgroundInScope, inScope(name, v, why)
	}
	if v := visibleVar(pass, call.Pos(), stack, func(v *types.Var) bool { return isRequest(v.Type()) }); v != "" {
		return BackgroundInScope, inScope(name, v+".Context()", why)
	}
	if v, ok := param(pass, stack, isCobraCommand, "cmd"); ok {
		if why != "" {
			return BackgroundCobra, name + " inside a cobra command, " + why + ": use context.WithoutCancel(" + v + ".Context()), which keeps the command's values and trace but is not cut short when a signal cancels the command"
		}
		return BackgroundCobra, name + " inside a cobra command: use " + v + ".Context(), the context the root command was run with, so a signal cancels the work (run the root with ExecuteContext and signal.NotifyContext)"
	}
	if v, ok := param(pass, stack, isTestingTB, "t"); ok {
		if handsToCleanupWaiter(pass, stack, st.funcs) {
			return "", ""
		}
		where := "a test helper"
		if inTestBody(pass, stack) {
			where = "a test"
		}
		return BackgroundTest, name + " in " + where + ": use " + v + ".Context(), which is cancelled when the test ends"
	}
	if d, ok := stack[outermostFunc(stack)].(*ast.FuncDecl); ok && d.Recv == nil && d.Name.Name == "init" {
		switch {
		case lifetimeRoot(pass, stack):
			return BackgroundInit, name + " in init" + lifetimeFix
		case installsDefault(pass, call, stack):
			return "", ""
		}
		return BackgroundInit, name + " in init: init runs on import with no caller to cancel or bound what it starts. Move the work to a function that takes ctx and call it from main or a constructor"
	}
	if decl, ok := stack[outermostFunc(stack)].(*ast.FuncDecl); ok && cleanupHelper(decl) {
		return Background, name + " in " + decl.Name.Name + ", a helper for cleanup: take ctx and derive from context.WithoutCancel(ctx), which keeps the caller's values but still runs once the caller's context (a t.Context(), a request's) is cancelled, as cleanup must"
	}
	if cancelOwned(pass, stack) {
		return "", ""
	}
	return Background, name + " creates a context from nothing: take ctx as the first parameter from the caller"
}

// cleanupHelper reports whether decl builds a context for cleanup or
// teardown, by its name or its doc comment: CleanupContext,
// teardownCtx, "returns a context for teardown".
func cleanupHelper(decl *ast.FuncDecl) bool {
	text := strings.ToLower(decl.Name.Name + " " + decl.Doc.Text())
	return strings.Contains(text, "cleanup") || strings.Contains(text, "teardown") || strings.Contains(text, "tear down")
}

// isParam reports whether x, the nil context a fallback replaces, is a
// parameter of a function in stack, directly or through the local it is
// copied to: a caller's value. A field or a global left nil is the
// type's own unset state, which a fallback (or a constructor) settles.
func isParam(pass *analysis.Pass, stack []ast.Node, x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	obj := pass.TypesInfo.Uses[id]
	if def, ok := ast.Unparen(definition(pass, stack, obj)).(*ast.Ident); ok {
		obj = pass.TypesInfo.Uses[def]
	}
	for _, n := range stack {
		ft := funcType(n)
		if ft == nil {
			continue
		}
		for _, field := range ft.Params.List {
			for _, name := range field.Names {
				if pass.TypesInfo.Defs[name] == obj {
					return true
				}
			}
		}
	}
	return false
}

// fieldReported reports whether the call atop stack is the value a struct
// literal or an assignment gives a field that struct-field already
// reports: one finding, at the field, says it.
func fieldReported(pass *analysis.Pass, stack []ast.Node, reported map[*types.Var]bool) bool {
	n := len(stack)
	if n < 3 || len(reported) == 0 {
		return false
	}
	call := stack[n-1].(ast.Expr)
	parent := stack[n-2]
	if kv, ok := parent.(*ast.KeyValueExpr); ok {
		v, _ := pass.TypesInfo.Uses[kv.Key.(*ast.Ident)].(*types.Var)
		return v != nil && reported[v]
	}
	if lit, ok := parent.(*ast.CompositeLit); ok {
		st, ok := types.Unalias(pass.TypesInfo.TypeOf(lit)).Underlying().(*types.Struct)
		if !ok {
			return false
		}
		i := slices.Index(lit.Elts, call)
		field, _ := fieldOf(pass, st, i, call)
		return field != nil && reported[field]
	}
	return false
}

// callbackParam returns the name of the context parameter of the
// innermost function literal in stack, when that literal is handed on (an
// argument, a goroutine, or a local passed as one) rather than run in
// place: the callback is given its own context, the one to use.
func callbackParam(pass *analysis.Pass, stack []ast.Node, ctxType types.Type) (string, bool) {
	i := innermostFunc(stack)
	lit, ok := stack[max(i, 0)].(*ast.FuncLit)
	if !ok || !handedOn(pass, stack, i) {
		return "", false
	}
	for _, field := range lit.Type.Params.List {
		if !implements(pass.TypesInfo.TypeOf(field.Type), ctxType) {
			continue
		}
		for _, id := range field.Names {
			return id.Name, true
		}
		return "_", true
	}
	return "", false
}

// lifetimeFix is the message for a package-level context and cancel func.
const lifetimeFix = " roots a package-level context and its cancel func: a process-lifetime context that any code can end and no caller owns. Own the lifetime in a server struct: keep ctx and cancel as its fields, set by its Start(ctx) from the ctx main passes and ended by its Stop"

// lifetimeRoot reports whether the call atop stack is the parent of
// context.WithCancel or WithCancelCause: a cancellable root, not a context
// work runs under now.
func lifetimeRoot(pass *analysis.Pass, stack []ast.Node) bool {
	parent, ok := parentCall(stack)
	return ok && isContextFunc(pass, parent, "WithCancel", "WithCancelCause")
}

// parentCall returns the call whose argument the call atop stack is.
func parentCall(stack []ast.Node) (*ast.CallExpr, bool) {
	if len(stack) < 2 {
		return nil, false
	}
	parent, ok := stack[len(stack)-2].(*ast.CallExpr)
	return parent, ok && slices.Contains(parent.Args, stack[len(stack)-1].(ast.Expr))
}

// inCleanup reports whether stack is inside a function literal handed to
// a testing Cleanup: t.Context() is cancelled before cleanups run, so a
// cleanup that must still reach a server needs a context of its own.
func inCleanup(pass *analysis.Pass, stack []ast.Node) bool {
	for i := len(stack) - 1; i > 0; i-- {
		lit, ok := stack[i].(*ast.FuncLit)
		if !ok {
			continue
		}
		call, ok := stack[i-1].(*ast.CallExpr)
		if ok && slices.Contains(call.Args, ast.Expr(lit)) && isTestingCleanup(pass, call) {
			return true
		}
	}
	return false
}

// isTestingCleanup reports whether call is the Cleanup method of a testing
// type.
func isTestingCleanup(pass *analysis.Pass, call *ast.CallExpr) bool {
	f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	return ok && f.Name() == "Cleanup" && f.Pkg() != nil && f.Pkg().Path() == "testing"
}

// handsToCleanupWaiter reports whether the call atop stack is an argument
// of a function of this package that registers a testing Cleanup, as Go's
// testenv.CommandContext does to wait for its command: t.Context() is
// cancelled before cleanups run, so it would end what the cleanup waits
// for.
func handsToCleanupWaiter(pass *analysis.Pass, stack []ast.Node, funcs map[*types.Func]*ast.FuncDecl) bool {
	parent, ok := parentCall(stack)
	if !ok {
		return false
	}
	fn, _ := typeutil.Callee(pass.TypesInfo, parent).(*types.Func)
	decl := funcs[fn]
	if decl == nil || decl.Body == nil {
		return false
	}
	found := false
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isTestingCleanup(pass, call) {
			found = true
		}
		return !found
	})
	return found
}

// boundsShutdown reports whether the call atop stack feeds
// context.WithTimeout or WithDeadline whose context is handed to a Stop,
// Shutdown or Close in the same function: the net/http Server.Shutdown
// idiom, a bounded stop that must run after the caller's context is done.
func boundsShutdown(pass *analysis.Pass, stack []ast.Node) bool {
	parent, ok := parentCall(stack)
	if !ok || len(stack) < 3 || !isContextFunc(pass, parent, "WithTimeout", "WithDeadline", "WithTimeoutCause", "WithDeadlineCause") {
		return false
	}
	assign, ok := stack[len(stack)-3].(*ast.AssignStmt)
	if !ok {
		return false
	}
	id, ok := assign.Lhs[0].(*ast.Ident)
	fn := innermostFunc(stack)
	if !ok || fn < 0 {
		return false
	}
	ctx := pass.TypesInfo.ObjectOf(id)
	found := false
	ast.Inspect(stack[fn], func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && stops(call.Fun) {
			for _, a := range call.Args {
				if ai, ok := a.(*ast.Ident); ok && pass.TypesInfo.Uses[ai] == ctx {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// stops reports whether fun is named for stopping something: Stop,
// Shutdown, Close, Drain, Terminate, GracefulStop, Exit, Quit and their
// longer forms.
func stops(fun ast.Expr) bool {
	var name string
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		name = f.Sel.Name
	case *ast.Ident:
		name = f.Name
	}
	l := strings.ToLower(name)
	for _, p := range []string{"stop", "shutdown", "close", "drain", "terminate", "graceful", "exit", "quit"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// reflectOnly reports whether the call atop stack sits in an argument of
// reflect.TypeOf or reflect.ValueOf: a context made to read its type, which
// no work runs under.
func reflectOnly(pass *analysis.Pass, stack []ast.Node) bool {
	for _, n := range stack[:len(stack)-1] {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			continue
		}
		if f, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func); ok && f.Pkg() != nil &&
			f.Pkg().Path() == "reflect" && (f.Name() == "TypeOf" || f.Name() == "ValueOf") {
			return true
		}
	}
	return false
}

// sentinelDecl reports whether the call atop stack initialises one of
// sentinels, a variable only ever compared.
func sentinelDecl(pass *analysis.Pass, stack []ast.Node, sentinels map[*types.Var]bool) bool {
	vs, ok := stack[len(stack)-2].(*ast.ValueSpec)
	if !ok {
		return false
	}
	for i, val := range vs.Values {
		if val == stack[len(stack)-1] && i < len(vs.Names) {
			v, ok := pass.TypesInfo.Defs[vs.Names[i]].(*types.Var)
			return ok && sentinels[v]
		}
	}
	return false
}

// installsDefault reports whether the call atop stack is handed to a
// function of this package whose other arguments are nil, constants or
// empty literals: init installing a default with nothing configured, which
// has no work for a caller to cancel.
func installsDefault(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node) bool {
	parent, ok := parentCall(stack)
	if !ok {
		return false
	}
	f, ok := typeutil.Callee(pass.TypesInfo, parent).(*types.Func)
	if !ok || f.Pkg() != pass.Pkg {
		return false
	}
	for _, a := range parent.Args {
		if a == ast.Expr(call) {
			continue
		}
		tv := pass.TypesInfo.Types[a]
		lit, isLit := ast.Unparen(a).(*ast.CompositeLit)
		if !tv.IsNil() && tv.Value == nil && (!isLit || len(lit.Elts) > 0) {
			return false
		}
	}
	return true
}

// inTestBody reports whether the innermost function in stack with a
// testing parameter is a test itself (a Test, Benchmark or Fuzz function,
// or a subtest's function literal) rather than a helper.
func inTestBody(pass *analysis.Pass, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		ft := funcType(stack[i])
		if ft == nil || !slices.ContainsFunc(ft.Params.List, func(f *ast.Field) bool {
			return isTestingTB(pass.TypesInfo.TypeOf(f.Type))
		}) {
			continue
		}
		decl, ok := stack[i].(*ast.FuncDecl)
		if !ok {
			return true
		}
		for _, p := range []string{"Test", "Benchmark", "Fuzz"} {
			if strings.HasPrefix(decl.Name.Name, p) {
				return true
			}
		}
		return false
	}
	return false
}

// inScope is the message for a context made from nothing beside ctx, one
// in scope; why says why the work must outlive ctx, or is "".
func inScope(name, ctx, why string) string {
	if why != "" {
		return name + " ignores " + ctx + ", a context already in scope, " + why + ": use context.WithoutCancel(" + ctx + "), which keeps its values and trace but not its cancellation, so the work is not cut short when " + ctx + " ends"
	}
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
// pos that satisfies want, or "". The named results of the functions in
// stack do not count: they hold nothing yet.
func visibleVar(pass *analysis.Pass, pos token.Pos, stack []ast.Node, want func(*types.Var) bool) string {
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
			if v, ok := obj.(*types.Var); ok && v.Parent() == s && !results[v] && want(v) {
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
