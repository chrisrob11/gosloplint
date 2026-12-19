package ctxthread

import (
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// maker is one context.Background or context.TODO call: what the check
// for it and its message depend on.
type maker struct {
	pass *analysis.Pass
	st   *state
	call *ast.CallExpr
	// stack is the nodes enclosing call, outermost first, ending with it.
	stack []ast.Node
	// name is the call as written: context.Background.
	name string
	// why says why the work must not end with the caller's context, or is "".
	why string
	// late is whether a caller runs the work once its context may have ended.
	late bool
}

// backgroundCase returns the check and message for call, a
// context.Background or context.TODO call enclosed by stack, or "" for
// none: the fix depends on what the code around it already has.
func backgroundCase(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, st *state) (check, msg string) {
	m := &maker{pass: pass, st: st, call: call, stack: stack, name: "context." + typeutil.Callee(pass.TypesInfo, call).Name()}
	if inCleanup(pass, stack) || boundsShutdown(pass, stack) {
		return "", ""
	}
	fn := innermostFunc(stack)
	if fn < 0 {
		return m.global()
	}
	ctxType := pass.TypesInfo.TypeOf(call)
	if holderGuarded(pass, stack) {
		return "", ""
	}
	if x, ok := nilGuarded(pass, stack, ctxType); ok {
		if optionalContext(pass, stack, x) || !isParam(pass, stack, x) {
			return "", ""
		}
		return BackgroundNilFallback, m.name + " replaces a nil " + types.ExprString(x) + ": the context package says never to pass a nil Context. " +
			"First have every caller, tests included, pass one (context.TODO() where none is at hand), then delete the fallback: " +
			"deleted while a caller still passes nil, it becomes a panic"
	}
	if x, ok := m.defaultContext(ctxType); ok {
		return "", ""
	} else if x != "" {
		return BackgroundNilFallback, m.name + " stands in for a nil " + x + ": the context package says never to pass a nil Context. " +
			"First have every caller, tests included, pass one (context.TODO() where none is at hand), then return " + x + " alone: " +
			"while a caller still passes nil, that hands on a nil context"
	}
	if fillsField(pass, stack, st.fieldReported) || fillsField(pass, stack, st.placeholders) || bridged(pass, stack) {
		return "", ""
	}
	if decl, ok := stack[fn].(*ast.FuncDecl); ok {
		if inner, ok := wrapped(pass, decl, call); ok {
			return m.wrapper(decl, inner, ctxType)
		}
	}
	decl, isDecl := stack[outermostFunc(stack)].(*ast.FuncDecl)
	inInit := isDecl && decl.Recv == nil && decl.Name.Name == "init"
	if !inInit && packageLifetime(pass, stack) {
		return Background, m.name + m.lifetime()
	}
	owner := cancelOwner(pass, stack)
	if owner == ownedByValue {
		return "", ""
	}
	if p, ok := callbackParam(pass, stack, ctxType); ok {
		return m.callback(p, stack[fn:])
	}
	m.why = outlives(pass, stack)
	if found, timer := besideDone(pass, stack); timer {
		return "", ""
	} else if found && m.why == "" {
		m.why = whySelect
	}
	threaded := func(v *types.Var) bool {
		return implements(v.Type(), ctxType) && !rootedLocal(pass, stack, v) && !ended(pass, stack, v) && !unset(pass, stack, v)
	}
	if v := visibleVar(pass, call.Pos(), stack, threaded); v != nil {
		ctx := v.Name()
		if pointsTo(v.Type(), "github.com/gin-gonic/gin", "Context") {
			// A *gin.Context is reused for the next request; the request's
			// own context is not.
			ctx += ".Request.Context()"
		}
		return m.inScope(ctx)
	}
	if v := visibleVar(pass, call.Pos(), stack, func(v *types.Var) bool { return isRequest(v.Type()) && !builtRequest(pass, stack, v) }); v != nil {
		return m.inScope(v.Name() + ".Context()")
	}
	if v, ok := param(pass, stack, isCobraCommand, "cmd"); ok {
		return m.cobra(v)
	}
	if v, ok := param(pass, stack, isTestingTB, "t"); ok {
		return m.test(v)
	}
	if inInit {
		return m.init()
	}
	fnObj, _ := enclosing(pass, stack).(*types.Func)
	if st.runs.inOnce(call) || fnObj != nil && onceOnly(pass, fnObj, st) {
		return "", ""
	}
	if owner != notOwned && m.why != whyUndo || blockingLock(pass, stack) {
		return "", ""
	}
	if !isDecl {
		return m.fromCaller(nil)
	}
	if why := noRoom(pass, decl, st); why != "" {
		if bounded(pass, stack) || adapts(pass, decl, call) {
			return "", ""
		}
		return Background, m.name + " in " + decl.Name.Name + ", " + why + ", so do not add a ctx parameter: bound the call with " +
			"context.WithTimeout when its work has a known limit, else run it under a context its owner keeps beside the cancel func, " +
			"made in the constructor or Start and cancelled in Close or Stop"
	}
	return m.fromCaller(decl)
}

// global is the case of a call outside any function.
func (m *maker) global() (check, msg string) {
	switch {
	case reflectOnly(m.pass, m.stack) || sentinelDecl(m.pass, m.stack, m.st.sentinels):
		return "", ""
	case lifetimeRoot(m.pass, m.stack):
		return BackgroundGlobal, m.name + " in a package-level variable" + m.lifetime()
	}
	return BackgroundGlobal, m.name + " in a package-level variable makes a context at import, which no caller can cancel: delete the variable and take ctx as the first parameter where it is used"
}

// wrapper is the case of decl only calling its context variant, inner.
func (m *maker) wrapper(decl *ast.FuncDecl, inner string, ctxType types.Type) (check, msg string) {
	if deprecated(decl.Doc) || satisfiesInterface(m.pass, decl) || callersLackContext(m.pass, decl, ctxType, m.st.files) ||
		noRoom(m.pass, decl, m.st) != "" {
		return "", ""
	}
	f := decl.Name.Name
	msg = f + " only calls " + inner + " with " + m.name + ": two names for one function. Have callers pass their ctx to " + inner + " and delete " + f
	if decl.Name.IsExported() {
		msg += ", or mark " + f + " Deprecated: if it must stay for compatibility"
	}
	return BackgroundWrapper, msg
}

// callback is the case of a function literal handed on to run later, given
// the context p ("_" when unnamed); inner is the stack from that literal.
func (m *maker) callback(p string, inner []ast.Node) (check, msg string) {
	msg = m.name + " ignores " + p + ", the context this callback is given: "
	if p == "_" {
		p = "ctx"
		msg = m.name + " ignores the context this callback is given: name that parameter ctx (now _) and "
	}
	if why := outlives(m.pass, inner); why != "" || !propagated(m.pass, m.stack) {
		if !m.has("go1.21") {
			return "", ""
		}
		if why == "" {
			why = "in a callback that may run once " + p + " is done"
		}
		return BackgroundInScope, msg + "use " + m.detached(p, why) + ": " + p + " itself would cut the work short, " + why
	}
	return BackgroundInScope, msg + "use " + p + ", so that cancelling it stops the call and comes back as the error the callback returns"
}

// inScope is the case of a context made from nothing beside ctx, one in
// scope.
func (m *maker) inScope(ctx string) (check, msg string) {
	msg = m.name + " ignores " + ctx + ", a context already in scope"
	switch {
	case m.why != "":
		if !m.has("go1.21") {
			return "", ""
		}
		return BackgroundInScope, msg + ", " + m.why + ": use " + m.detached(ctx, m.why) + ", so the work is not cut short when " + ctx + " ends"
	case propagated(m.pass, m.stack):
		return BackgroundInScope, msg + ": pass " + ctx + ", so that cancelling it stops the call and comes back as the error this function returns" +
			m.unless(ctx, mustFinish) + m.pausing(ctx)
	}
	keep := "use context.WithoutCancel(" + ctx + "), which keeps its values and trace and, like " + m.name + ", is never cancelled"
	if !m.has("go1.21") {
		keep = "keep " + m.name + " and say why in a comment (context.WithoutCancel needs Go 1.21)"
	}
	return BackgroundInScope, msg + ", and drops its deadline, cancellation and values: pass " + ctx +
		" if this work should stop when the caller gives up; if it must finish, or you cannot tell, " + keep + m.pausing(ctx)
}

// cobra is the case of a call in a cobra command, whose parameter is v.
func (m *maker) cobra(v string) (check, msg string) {
	const unrun = ". That context is nil until the root command is executed: a test that calls this function directly must give its command one with SetContext"
	const root = ", the context the root command was run with. Under a plain Execute that is context.Background, so nothing else changes"
	const signals = ". Run the root with signal.NotifyContext and ExecuteContext only once every long-running command stops when its context ends: " +
		"NotifyContext keeps Ctrl-C from ending the process by itself"
	ctx := v + ".Context()"
	switch m.why {
	case "":
	case whyCallback, whyReturned, whyKept:
		return BackgroundCobra, m.name + " inside a cobra command: use " + ctx + root + m.unless(ctx, mustFinish) + signals + unrun
	default:
		if !m.has("go1.21") {
			return "", ""
		}
		return BackgroundCobra, m.name + " inside a cobra command, " + m.why + ": use " + m.detached(ctx, m.why) +
			", so the work is not cut short when a signal cancels the command" + unrun
	}
	return BackgroundCobra, m.name + " inside a cobra command: use " + ctx + root + m.pausing(ctx) + signals + unrun
}

// test is the case of a call in a test or a test helper, whose testing
// parameter is v.
func (m *maker) test(v string) (check, msg string) {
	if handsToCleanupWaiter(m.pass, m.stack, m.st.funcs) {
		return "", ""
	}
	body := inTestBody(m.pass, m.stack)
	where := " in a test helper"
	if body {
		where = " in a test"
	}
	if !m.has("go1.24") {
		if bounded(m.pass, m.stack) {
			return "", ""
		}
		return BackgroundTest, m.name + where + ", which nothing cancels when the test ends: use ctx, cancel := context.WithCancel(" + m.name +
			"()) and " + v + ".Cleanup(cancel) (" + v + ".Context() needs Go 1.24)"
	}
	msg = m.name + where + ": use " + v + ".Context(), which is cancelled when the test ends"
	if !body {
		msg += ", just before its Cleanup functions run; where a Cleanup function calls this helper, use context.WithoutCancel(" + v + ".Context())"
	}
	return BackgroundTest, msg
}

// init is the case of a call in an init function.
func (m *maker) init() (check, msg string) {
	switch {
	case lifetimeRoot(m.pass, m.stack):
		return BackgroundInit, m.name + " in init" + m.lifetime()
	case installsDefault(m.pass, m.call, m.stack):
		return "", ""
	}
	return BackgroundInit, m.name + " in init: init runs on import with no caller to cancel or bound what it starts. Move the work to a function that takes ctx and call it from main or a constructor"
}

// fromCaller is the case of a call with no context in scope, in a function
// whose signature is free to take one: decl, or a function literal when decl
// is nil.
func (m *maker) fromCaller(decl *ast.FuncDecl) (check, msg string) {
	f := "this function"
	obj := enclosing(m.pass, m.stack)
	if obj != nil {
		f = obj.Name()
	}
	if decl != nil && m.soleResult(decl) {
		msg = m.name + " creates a context from nothing, and " + f + " hands it out: delete " + f + ", and have each caller pass the context it has " +
			"(t.Context() in a test), taking ctx as its first parameter where it has none"
		if exportedAPI(m.pass, decl) {
			msg += "; if code outside this module calls " + f + ", mark it Deprecated: instead"
		}
		return Background, msg + m.unless("ctx", mustFinish)
	}
	take := "add ctx as the first parameter of " + f
	if decl != nil && exportedAPI(m.pass, decl) {
		take += " (if code outside this module calls " + f + ", add a variant that takes ctx instead and mark " + f + " Deprecated:)"
	}
	rest := m.ripple(f, obj) + m.unused(f, obj)
	why := m.why
	if fn, ok := obj.(*types.Func); ok && why == "" {
		if by := m.st.late(m.pass, fn); by != "" {
			m.late, why = true, "and "+by
		}
	}
	if why != "" {
		if !m.has("go1.21") {
			return "", ""
		}
		return Background, m.name + " creates a context from nothing, " + why + ": " + take + " and use " + m.detached("ctx", why) +
			". Do not use ctx itself here: the work would be cut short when the caller's context ends" + rest
	}
	msg = m.name + " creates a context from nothing, so no caller can cancel or bound this work: " + take + ", "
	const each = "have each caller pass the one it has"
	switch calls := consumers(m.pass, m.stack, map[types.Object]bool{}); {
	case len(calls) == 0:
		return Background, msg + "pass it here, and " + each + m.handing(f, obj, mustOutlive) + rest
	case propagated(m.pass, m.stack), sleepingLoop(m.pass, m.stack) && returnsError(m.pass, m.stack):
		return Background, msg + "pass it here, and " + each + m.handing(f, obj, mustFinish) + m.pausing("ctx") + rest
	}
	return Background, msg + each + ", and " + m.unreported(f, obj) + rest
}

// unreported is what to pass here when f, the function obj, does not return
// the error of a call cut short: ctx itself would turn a caller's cancel
// into a wrong answer, or lose a write with no sign.
func (m *maker) unreported(f string, obj types.Object) string {
	if !m.has("go1.21") {
		return "pass it here once " + f + " returns the error of a cancelled call: now it does not, so a cancel would pass for a real answer. " +
			"Until then keep " + m.name + " and say why in a comment"
	}
	out := "use context.WithoutCancel(ctx) here, which like " + m.name + " is never cancelled but keeps the caller's values and trace. " +
		f + " does not return the error of a cancelled call, so a cancel of ctx itself would pass for a real answer"
	if m.st.runs.gone[obj] {
		return out + ". A goroutine runs " + f + ": pass ctx itself only where it is the context of the server that ends that goroutine, never a request's"
	}
	return out + ": to let callers stop this work, return that error first"
}

// handing says which context the callers of obj, the function f, are to
// pass. One started with go may outlive its caller, so not that caller's own.
func (m *maker) handing(f string, obj types.Object, when string) string {
	if !m.st.runs.gone[obj] {
		return m.unless("ctx", when)
	}
	out := ". A goroutine runs " + f + " and may outlive the code that starts it: pass it there the context of the server or component that ends it"
	if m.has("go1.21") {
		out += ", or context.WithoutCancel(ctx)"
	}
	return out + ", never a request's own"
}

// unused is said of obj, the function f, when nothing in the package uses it
// and other modules cannot: it may be dead code, and then a parameter is no
// fix.
func (m *maker) unused(f string, obj types.Object) string {
	fn, ok := obj.(*types.Func)
	if !ok || m.st.uses[fn] != nil || fn.Exported() && importable(m.pass) {
		return ""
	}
	return ". Nothing in this package calls " + f + ": if nothing else in the module does, delete it instead"
}

// has reports whether the Go version of the file has an API added in since.
func (m *maker) has(since string) bool { return goHas(m.pass, m.call.Pos(), since) }

// detached is the context to use for work that must not end with ctx for
// the reason why, and what else that work needs.
func (m *maker) detached(ctx, why string) string {
	out := "context.WithoutCancel(" + ctx + ")"
	if ends := []string{whyFailed, whyEnded, whyDeferred, whyUndo, whyShutdown}; (m.late || slices.Contains(ends, why)) && !bounded(m.pass, m.stack) && !m.handsOn() {
		out += " under a context.WithTimeout"
	}
	return out + ", which keeps its values and trace but not its cancellation"
}

// handsOn reports whether the function around the call returns a context: one
// bounded there would come back cancelled by the function's own defer, or
// its cancel would be lost.
func (m *maker) handsOn() bool {
	ft := funcType(m.stack[innermostFunc(m.stack)])
	if ft.Results == nil {
		return false
	}
	ctx := m.pass.TypesInfo.TypeOf(m.call)
	return slices.ContainsFunc(ft.Results.List, func(f *ast.Field) bool { return types.Identical(m.pass.TypesInfo.TypeOf(f.Type), ctx) })
}

// soleResult reports whether decl does nothing but return the call.
func (m *maker) soleResult(decl *ast.FuncDecl) bool {
	if len(decl.Body.List) != 1 {
		return false
	}
	ret, ok := decl.Body.List[0].(*ast.ReturnStmt)
	return ok && len(ret.Results) == 1 && ast.Unparen(ret.Results[0]) == m.call
}

// When to pass the detached context and not ctx, for unless.
const (
	mustFinish  = "for work that must finish even after the caller gives up or the server stops (saving state, applying a log entry, undoing a step)"
	mustOutlive = "where what is given this context lives on after the caller's ends (a server, a cached client)"
)

// unless offers the detached context beside a message that says to pass
// ctx.
func (m *maker) unless(ctx, when string) string {
	if !m.has("go1.21") {
		return ""
	}
	return "; " + when + ", pass context.WithoutCancel(" + ctx + ") instead"
}

// pausing is what a loop around the call needs once ctx can end: a
// time.Sleep between tries would keep retrying a cancelled call.
func (m *maker) pausing(ctx string) string {
	if !sleepingLoop(m.pass, m.stack) {
		return ""
	}
	return ". This loop must then stop when " + ctx + " ends: replace its time.Sleep(d) with select { case <-" + ctx + ".Done(): return; case <-time.After(d): }"
}

// exportedAPI reports whether other modules can call decl: an exported
// function, or method of an exported type, of a package outside internal.
func exportedAPI(pass *analysis.Pass, decl *ast.FuncDecl) bool {
	if !decl.Name.IsExported() || !importable(pass) {
		return false
	}
	if decl.Recv == nil {
		return true
	}
	named := receiverNamed(pass, decl)
	return named != nil && named.Obj().Exported()
}

// cleanupHelper reports whether decl's work is cleanup, by its name
// (CleanupContext, teardownCtx, rollbackTx), or it builds a context for
// cleanup, by its doc ("returns a context for teardown").
func cleanupHelper(decl *ast.FuncDecl) bool {
	name := strings.ToLower(decl.Name.Name)
	return strings.Contains(name, "cleanup") || strings.Contains(name, "teardown") || undoes(name) || cleanupDoc.MatchString(decl.Doc.Text())
}

// cleanupDoc matches a doc comment that says the function makes a context
// for cleanup.
var cleanupDoc = regexp.MustCompile(`(?i)\b(context|ctx)\b[^.]*\b(clean-?up|teardown|tear down)`)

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

// fillsField reports whether the call atop stack is the value a struct
// literal gives one of fields.
func fillsField(pass *analysis.Pass, stack []ast.Node, fields map[*types.Var]bool) bool {
	n := len(stack)
	if n < 3 || len(fields) == 0 {
		return false
	}
	call := stack[n-1].(ast.Expr)
	parent := stack[n-2]
	if kv, ok := parent.(*ast.KeyValueExpr); ok {
		v, _ := pass.TypesInfo.Uses[kv.Key.(*ast.Ident)].(*types.Var)
		return v != nil && fields[v]
	}
	if lit, ok := parent.(*ast.CompositeLit); ok {
		st, ok := types.Unalias(pass.TypesInfo.TypeOf(lit)).Underlying().(*types.Struct)
		if !ok {
			return false
		}
		i := slices.Index(lit.Elts, call)
		field, _ := fieldOf(pass, st, i, call)
		return field != nil && fields[field]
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

// lifetime is the message for a package-level context and cancel func. One
// the code ends and makes anew has no Start to set it once.
func (m *maker) lifetime() string {
	msg := " roots a package-level context and its cancel func: a process-lifetime context that any code can end and no caller owns. Own the lifetime in a server struct: keep ctx and cancel as its fields, "
	var ctx types.Object
	switch s := m.stack[len(m.stack)-3].(type) {
	case *ast.AssignStmt:
		if id, ok := s.Lhs[0].(*ast.Ident); ok {
			ctx = m.pass.TypesInfo.ObjectOf(id)
		}
	case *ast.ValueSpec:
		ctx = m.pass.TypesInfo.Defs[s.Names[0]]
	}
	if f := reassignedBy(m.pass, ctx, m.st.files); f != "" {
		return msg + "made in its constructor, and make " + f + ", which replaces them, a method that ends the old one and sets the new one under the struct's lock; its Stop ends the last"
	}
	return msg + "set by its Start(ctx) from the ctx main passes and ended by its Stop"
}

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
	if !ok || len(stack) < 3 || !timed(pass, parent) {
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
		if ok && stops(call) {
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

// stops reports whether call calls something named for stopping something: Stop,
// Shutdown, Close, Drain, Terminate, GracefulStop, Exit, Quit and their
// longer forms.
func stops(call *ast.CallExpr) bool {
	return startsWith(calleeName(call), "stop", "shutdown", "close", "drain", "terminate", "graceful", "exit", "quit")
}

// undoes reports whether name is that of a function that takes back or lets
// go of what earlier work did or holds: rollback, unlock, releaseLease.
func undoes(name string) bool {
	return startsWith(name, "cleanup", "teardown", "rollback", "abort", "release", "unlock", "revert", "undo", "discard", "revoke", "deregister", "unregister")
}

// startsWith reports whether name starts with one of words, case aside.
func startsWith(name string, words ...string) bool {
	l := strings.ToLower(name)
	return slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(l, w) })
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
	outer, ok := onlyCall(decl)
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

// onlyCall returns the call that is decl's whole body.
func onlyCall(decl *ast.FuncDecl) (*ast.CallExpr, bool) {
	if decl.Body == nil || len(decl.Body.List) != 1 {
		return nil, false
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
	call, ok := expr.(*ast.CallExpr)
	return call, ok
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

// visibleVar returns the innermost local variable visible at pos that
// satisfies want, or nil. The named results of the functions in
// stack do not count: they hold nothing yet.
func visibleVar(pass *analysis.Pass, pos token.Pos, stack []ast.Node, want func(*types.Var) bool) *types.Var {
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
				return v
			}
		}
	}
	return nil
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

// goHas reports whether the Go version the file at pos is written for (its
// build constraint's, else its go.mod's) has an API added in since, such as
// "go1.24". A package loaded with no version is taken as current.
func goHas(pass *analysis.Pass, pos token.Pos, since string) bool {
	v := pass.Pkg.GoVersion()
	for _, f := range pass.Files {
		if f.FileStart <= pos && pos < f.FileEnd && version.IsValid(pass.TypesInfo.FileVersions[f]) {
			v = pass.TypesInfo.FileVersions[f]
		}
	}
	return !version.IsValid(v) || version.Compare(v, since) >= 0
}
