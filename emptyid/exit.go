package emptyid

import (
	"go/ast"
	"go/constant"
	"go/types"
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
// guard outside one, or inside a function literal.
type funcInfo struct {
	name string
	sig  *types.Signature
}

// enclosing returns the innermost function on stack. A function literal is
// left zero: it is nearly always a callback (an event listener, a visitor, a
// walk or filter func), where returning early on an empty ID skips one item
// the way continue does in a loop.
func (c *checker) enclosing(stack []ast.Node) funcInfo {
	for i := len(stack) - 1; i >= 0; i-- {
		switch f := stack[i].(type) {
		case *ast.FuncDecl:
			fn := funcInfo{name: f.Name.Name}
			if obj, ok := c.pass.TypesInfo.Defs[f.Name].(*types.Func); ok {
				fn.sig = obj.Signature()
			}
			return fn
		case *ast.FuncLit:
			return funcInfo{}
		}
	}
	return funcInfo{}
}

// grants reports whether the function's name or its bool result says the
// bool is a permission: Allow, CanEdit, IsActionAllowed, CheckAccess, a
// result named ok or allowed.
func (fn funcInfo) grants(boolAt int) bool {
	words := camel.Words(fn.name)
	if len(words) > 0 && grantVerbs[strings.ToLower(words[0])] {
		return true
	}
	for _, w := range words {
		if grantWords[strings.ToLower(w)] {
			return true
		}
	}
	return grantWords[strings.ToLower(fn.sig.Results().At(boolAt).Name())]
}

var (
	grantVerbs = map[string]bool{
		"allow": true, "can": true, "may": true, "check": true, "authorize": true, "authorise": true,
		"verify": true, "valid": true, "validate": true, "permit": true,
	}
	grantWords = map[string]bool{
		"ok": true, "allowed": true, "permitted": true, "authorized": true, "authorised": true, "granted": true,
	}
)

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
// the empty ID, and which check that is. Statements before the exit that
// report (a log, an error, a send, a response) make it loud.
//
// Not silent, because Go means them: continue, which filters an empty entry
// out of data; a nil returned for a pointer, map, slice or interface with no
// error beside it, which says "absent"; a bare return from a function that
// removes; and a bare return from a function with results.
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
		if results.Len() > 0 || fn.removes() {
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
	return nilError, returnsNilError
}

// failsOpen reports whether ret returns the constant true as the function's
// first bool result, with any error beside it nil, from a function that
// grants permission.
func (c *checker) failsOpen(fn funcInfo, ret *ast.ReturnStmt) bool {
	results := fn.sig.Results()
	boolAt := -1
	for i := range results.Len() {
		t := results.At(i).Type()
		if isError(t) && !c.pass.TypesInfo.Types[ret.Results[i]].IsNil() {
			return false
		}
		if b, ok := t.Underlying().(*types.Basic); ok && b.Kind() == types.Bool && boolAt < 0 {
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
			signal = c.reports(n)
		}
		return !signal
	})
	return signal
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
