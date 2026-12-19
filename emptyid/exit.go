package emptyid

import (
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// The checks, by the category of their findings, which a baseline key and a
// //gosloplint:ignore emptyid:<check> directive name. The core finding, a
// guard that returns a nil error, has no category: it is what emptyid has
// always reported, so a baseline's "emptyid" count still holds it.
const (
	nilError = ""
	// FailOpen is a guard that returns true from a permission check: an
	// empty ID granted access.
	FailOpen = "fail-open"
	// NoOp is a guard that leaves a function with no results: the call does
	// nothing and no one hears of it.
	NoOp = "no-op"
)

// Checks is every check with a category.
var Checks = []string{FailOpen, NoOp}

// funcInfo is the declared function a guard sits in; its sig is nil for a
// guard outside one, or inside a function literal. recv names the type it
// is a method of, if any.
type funcInfo struct {
	name, recv string
	doc        string
	obj        *types.Func
	sig        *types.Signature
	body       *ast.BlockStmt
}

// enclosing returns the innermost function on stack. A function literal is
// left zero: it is nearly always a callback (an event listener, a visitor, a
// walk or filter func), where returning early on an empty ID skips one item
// the way continue does in a loop.
func (c *checker) enclosing(stack []ast.Node) funcInfo {
	for i := len(stack) - 1; i >= 0; i-- {
		switch f := stack[i].(type) {
		case *ast.FuncDecl:
			fn := funcInfo{name: f.Name.Name, doc: f.Doc.Text(), body: f.Body}
			if f.Recv != nil && len(f.Recv.List) == 1 {
				fn.recv = recvName(f.Recv.List[0].Type)
			}
			if obj, ok := c.pass.TypesInfo.Defs[f.Name].(*types.Func); ok {
				fn.obj, fn.sig = obj, obj.Signature()
			}
			return fn
		case *ast.FuncLit:
			return funcInfo{}
		}
	}
	return funcInfo{}
}

// recvName is the name of a receiver's type: T of T, *T, T[K] and *T[K].
func recvName(e ast.Expr) string {
	switch t := ast.Unparen(e).(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// grants reports whether the function is a permission check: its name
// starts Allow, Authorize, Permit, Grant or Can, or reads IsXAllowed, and
// its bool result, if named, says allowed. A bool named ok, skip or found
// is something else (a lookup hit, an entry to skip), and so is a predicate
// named for what it filters (responsesEnumAllowed, mayBeIn, validateName):
// true from them grants nothing.
func (fn funcInfo) grants(boolAt int) bool {
	if n := strings.ToLower(fn.sig.Results().At(boolAt).Name()); n != "" && !grantWords[n] {
		return false
	}
	words := camel.Words(fn.name)
	if len(words) == 0 {
		return false
	}
	first, last := strings.ToLower(words[0]), strings.ToLower(words[len(words)-1])
	return grantVerbs[first] || first == "is" && grantWords[last]
}

var (
	grantVerbs = map[string]bool{
		"allow": true, "allows": true, "authorize": true, "authorise": true, "authorizes": true,
		"authorises": true, "permit": true, "permits": true, "grant": true, "grants": true, "can": true,
	}
	grantWords = map[string]bool{
		"allowed": true, "permitted": true, "authorized": true, "authorised": true, "granted": true,
	}
)

// optional reports whether the function says an empty input is nothing to
// do: its name starts Try or Maybe (a best-effort call), or a sentence of
// its doc comment about an empty value says it is valid or what it means
// (a no-op, ignored, allowed, off, the default, "means no override"), or
// the doc says the step is taken "if requested".
func (fn funcInfo) optional() bool {
	words := camel.Words(fn.name)
	if len(words) > 0 && (strings.EqualFold(words[0], "try") || strings.EqualFold(words[0], "maybe")) {
		return true
	}
	if ifRequested.MatchString(strings.ToLower(fn.doc)) {
		return true
	}
	for _, s := range strings.Split(strings.ToLower(fn.doc), ".") {
		if !emptyWord.MatchString(s) && !strings.Contains(s, `""`) {
			continue
		}
		if refusal(s) {
			continue
		}
		for _, w := range emptyMeanings {
			if strings.Contains(s, w) {
				return true
			}
		}
	}
	return false
}

// emptyMeanings are the words a doc comment uses to say an empty value is
// valid and what it stands for.
var emptyMeanings = []string{
	"no-op", "noop", "no op", "does nothing", "ignored", "nothing to do", "legitimate",
	"allowed", "is off", "disabled", "means", "default", "optional",
}

// removesIf reports whether the function removes on a condition
// (clearActiveIfMatches, deleteIfExists): it is idempotent by its name, so
// nothing to remove is success, as os.RemoveAll on a missing path is.
func (fn funcInfo) removesIf() bool {
	if !fn.removes() {
		return false
	}
	for _, w := range camel.Words(fn.name) {
		if strings.EqualFold(w, "if") {
			return true
		}
	}
	return false
}

// removes reports whether the function's name says it takes something away:
// removing what was never stored is rightly nothing to do, as delete on a
// missing map key is, and a function with no results has no cheap way to
// say more. One with an error result does, so it is still reported.
func (fn funcInfo) removes() bool {
	words := camel.Words(fn.name)
	return len(words) > 0 && removalVerbs[strings.ToLower(words[0])]
}

var removalVerbs = map[string]bool{
	"clear": true, "remove": true, "delete": true, "del": true, "release": true, "revoke": true,
	"invalidate": true, "forget": true, "unbind": true, "unregister": true, "unset": true,
	"evict": true, "drop": true, "purge": true, "close": true, "cancel": true, "stop": true,
	"reset": true, "untrack": true, "unsubscribe": true, "unwatch": true, "discard": true,
	"expire": true, "prune": true, "detach": true, "disconnect": true, "cleanup": true,
}

// silentExit reports whether body does nothing but leave in a way that hides
// the empty ID, and which check that is. A statement that reports (a log, a
// send, a response) or calls anything makes it loud. Not silent, as Go means
// them: continue; a nil pointer, map, slice or interface with no error
// beside it; a bare return from a function that removes, or that has
// results.
func (c *checker) silentExit(fn funcInfo, body []ast.Stmt) (string, bool) {
	if len(body) == 0 || fn.sig == nil {
		return "", false
	}
	for _, st := range body[:len(body)-1] {
		if c.maySignal(st) {
			return "", false
		}
	}
	ret, ok := body[len(body)-1].(*ast.ReturnStmt)
	if !ok {
		return "", false
	}
	results := fn.sig.Results()
	if len(ret.Results) == 0 {
		if results.Len() > 0 || fn.removes() || fn.optional() {
			return "", false
		}
		return NoOp, true
	}
	if len(ret.Results) != results.Len() {
		return "", false
	}
	if c.failsOpen(fn, ret) {
		return FailOpen, true
	}
	returnsNilError := false
	for i, r := range ret.Results {
		if !c.pass.TypesInfo.Types[r].IsNil() {
			return "", false
		}
		returnsNilError = returnsNilError || isError(results.At(i).Type())
	}
	return nilError, returnsNilError && !fn.optional() && !fn.removesIf()
}

// failsOpen reports whether ret returns the constant true as the function's
// only bool result, with any error beside it nil, from a function that
// grants permission.
func (c *checker) failsOpen(fn funcInfo, ret *ast.ReturnStmt) bool {
	results := fn.sig.Results()
	boolAt := -1
	for i := range results.Len() {
		t := results.At(i).Type()
		if isError(t) && !c.pass.TypesInfo.Types[ret.Results[i]].IsNil() {
			return false
		}
		if b, ok := t.Underlying().(*types.Basic); ok && b.Kind() == types.Bool {
			if boolAt >= 0 {
				return false
			}
			boolAt = i
		}
	}
	if boolAt < 0 {
		return false
	}
	v := c.pass.TypesInfo.Types[ret.Results[boolAt]].Value
	return v != nil && v.Kind() == constant.Bool && constant.BoolVal(v) && fn.grants(boolAt)
}

var errorType = types.Universe.Lookup("error").Type()

func isError(t types.Type) bool {
	return types.Identical(t, errorType)
}

// maySignal reports whether a statement surfaces a problem: it calls
// something whose name says it logs, prints, fails or builds an error,
// writes an HTTP response, sends on a channel, or sets an error.
func (c *checker) maySignal(st ast.Stmt) bool {
	signal := false
	ast.Inspect(st, func(n ast.Node) bool {
		if signal {
			return false
		}
		switch n := n.(type) {
		case *ast.SendStmt:
			signal = true
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				signal = signal || c.errorSlot(l)
			}
		case *ast.CallExpr:
			signal = c.reports(n) || !c.pure(n)
		}
		return !signal
	})
	return signal
}

// pure reports whether call is of a builtin, a conversion or the strings
// package: it changes nothing a caller could see.
func (c *checker) pure(call *ast.CallExpr) bool {
	if tv := c.pass.TypesInfo.Types[call.Fun]; tv.IsType() || tv.IsBuiltin() {
		return true
	}
	name, ok := exprName(call.Fun)
	return ok && strings.HasPrefix(name, "strings.")
}

// errorSlot reports whether e holds an error: typed error, or named err,
// error or errs.
func (c *checker) errorSlot(e ast.Expr) bool {
	if t := c.pass.TypesInfo.TypeOf(e); t != nil && types.Implements(t, errorType.Underlying().(*types.Interface)) {
		return true
	}
	name, ok := exprName(e)
	if !ok {
		return false
	}
	words := camel.Words(name)
	return len(words) > 0 && errorWords[strings.ToLower(words[len(words)-1])]
}

var errorWords = map[string]bool{"err": true, "error": true, "errs": true, "errors": true}

// reports reports whether call surfaces something: its name holds a word of
// signalWords, or it is handed or called on an http.ResponseWriter.
func (c *checker) reports(call *ast.CallExpr) bool {
	if name, ok := exprName(call.Fun); ok {
		l := strings.ToLower(name)
		if strings.Contains(l, "panic") || strings.Contains(l, "error") || strings.Contains(l, "warn") ||
			strings.Contains(l, "wrap") || strings.Contains(l, "new") && strings.Contains(l, "err") {
			return true
		}
		for _, part := range strings.Split(name, ".") {
			for _, w := range camel.Words(part) {
				if signalWords[strings.ToLower(w)] {
					return true
				}
			}
		}
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && c.responseWriter(sel.X) {
		return true
	}
	for _, a := range call.Args {
		if c.responseWriter(a) {
			return true
		}
	}
	return false
}

var signalWords = map[string]bool{
	"log": true, "logf": true, "logger": true, "slog": true, "klog": true, "glog": true, "zlog": true,
	"debug": true, "debugf": true, "info": true, "infof": true,
	"print": true, "printf": true, "println": true, "fprint": true, "fprintf": true, "fprintln": true,
	"fatal": true, "fatalf": true, "fail": true, "failf": true, "failed": true, "failure": true,
	"err": true, "errs": true, "hint": true, "report": true, "reportf": true, "notify": true,
	"alert": true, "abort": true, "reject": true, "deny": true,
}

// responseWriter reports whether e is a net/http.ResponseWriter.
func (c *checker) responseWriter(e ast.Expr) bool {
	named, ok := types.Unalias(c.pass.TypesInfo.TypeOf(e)).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "net/http" && obj.Name() == "ResponseWriter"
}

// emptyWord matches the word empty, not emptyid or emptyDir.
var emptyWord = regexp.MustCompile(`\bempty\b`)
