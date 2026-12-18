// Package testsleep defines an Analyzer that reports time.Sleep in a test
// file.
//
// A test that sleeps to wait for something is a flaky test: the sleep is too
// short on a loaded machine and too long everywhere else. Poll the condition
// with a deadline, wait on a signal the code gives, or, when the delay is
// what the test checks, run the test inside synctest.Test, where time.Sleep
// advances a fake clock and costs nothing.
//
// Reported, in _test.go files:
//   - a call to time.Sleep (the core case, with no category);
//   - fake-latency: one inside a method or an HTTP handler or round tripper
//     (a func taking an *http.Request or http.ResponseWriter), where a fake
//     simulates latency. Every test that uses the fake then waits in real
//     time; block on the request's context or a channel the test closes.
//
// Not reported, since both are already the idiomatic form:
//   - a sleep in a synctest bubble: in a function that uses testing/synctest
//     (synctest.Test, synctest.Wait), or, in a file that imports it, in a
//     helper or method rather than a Test, Benchmark or Fuzz function. The
//     bubble's fake clock makes the sleep instant and deterministic;
//   - a sleep in a polling loop with a deadline: a for loop whose condition,
//     post statement or body calls time.Now, time.Since or time.Until,
//     receives from a chan time.Time (a timer, a ticker, time.After) or calls
//     a context's Done or Err. That is a hand-written require.Eventually.
package testsleep

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// FakeLatency is the check for a sleep in a fake: a method or an HTTP
// handler.
const FakeLatency = "fake-latency"

// Checks is every check with a category of its own; the core case has none.
var Checks = []string{FakeLatency}

// Analyzer reports a call to time.Sleep in a _test.go file.
var Analyzer = &analysis.Analyzer{
	Name: "testsleep",
	Doc:  "testsleep: report time.Sleep in a test file\n\nSleeping to wait for something makes a test slow and flaky. Poll the condition with a deadline, wait on a channel or sync.WaitGroup the code signals, or run a test of a timeout inside synctest.Test. fake-latency: a sleep in a fake (a method or HTTP handler) should block on the request's context or a channel the test closes. Sleeps in a synctest bubble and in a polling loop with a deadline are not reported.",
	URL:  "https://github.com/chrisrob11/gosloplint#testsleep",
	Run:  run,
}

const (
	waitMsg = "time.Sleep waits a fixed time, not for the condition, so the test is slow when it passes and flaky on a loaded machine: " +
		"poll the condition with a deadline (require.Eventually, or a loop on time.Now), wait on a channel or sync.WaitGroup the code signals, " +
		"or, if the delay is what the test checks, run the test inside synctest.Test so it runs instantly and deterministically"
	fakeMsg = FakeLatency + ": time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: " +
		"block on %s, so the fake is deterministic and costs no wall-clock time"
)

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, file) {
			continue
		}
		bubbleFile := imports(file, "testing/synctest")
		var stack []ast.Node
		ast.Inspect(file, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return false
			}
			stack = append(stack, n)
			if call, ok := n.(*ast.CallExpr); ok && isSleep(pass.TypesInfo, call) {
				report(pass, call, stack, bubbleFile)
			}
			return true
		})
	}
	return nil, nil
}

func report(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node, bubbleFile bool) {
	if bubbleFile && inBubble(pass.TypesInfo, stack) || polls(pass.TypesInfo, stack) {
		return
	}
	if fake, ok := fakeOf(pass.TypesInfo, stack); ok {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: fmt.Sprintf(fakeMsg, fake)})
		return
	}
	pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: waitMsg})
}

func imports(file *ast.File, path string) bool {
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) == path {
			return true
		}
	}
	return false
}

// inBubble reports whether the top-level function holding the sleep runs in
// a synctest bubble: it uses synctest itself, or it is a helper or method,
// which in a file that imports synctest the bubbles call.
func inBubble(info *types.Info, stack []ast.Node) bool {
	fn := topFunc(stack)
	if fn == nil {
		return false
	}
	if fn.Recv == nil && isEntry(fn.Name.Name) && !usesPkg(info, fn, "testing/synctest") {
		return false
	}
	return true
}

func topFunc(stack []ast.Node) *ast.FuncDecl {
	for _, n := range stack {
		if fn, ok := n.(*ast.FuncDecl); ok {
			return fn
		}
	}
	return nil
}

// isEntry reports whether name is that of a function go test runs.
func isEntry(name string) bool {
	for _, p := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func usesPkg(info *types.Info, n ast.Node, path string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !found {
			if obj := info.Uses[id]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == path {
				found = true
			}
		}
		return !found
	})
	return found
}

// polls reports whether the sleep sits in a for loop of its own function
// that keeps a deadline: the loop calls time.Now, time.Since or time.Until,
// receives from a chan time.Time, or calls a context's Done or Err.
func polls(info *types.Info, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.ForStmt, *ast.RangeStmt:
			if keepsDeadline(info, n) {
				return true
			}
		}
	}
	return false
}

func keepsDeadline(info *types.Info, loop ast.Node) bool {
	found := false
	ast.Inspect(loop, func(n ast.Node) bool {
		if found {
			return false
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.UnaryExpr:
			found = n.Op == token.ARROW && isTimeChan(info.TypeOf(n.X))
		case *ast.CallExpr:
			found = isClockRead(info, n)
		}
		return !found
	})
	return found
}

func isTimeChan(t types.Type) bool {
	ch, ok := types.Unalias(t).(*types.Chan)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ch.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "time" && named.Obj().Name() == "Time"
}

// isClockRead reports whether call is time.Now, time.Since or time.Until, or
// a context.Context's Done or Err.
func isClockRead(info *types.Info, call *ast.CallExpr) bool {
	fn := callee(info, call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "time":
		return fn.Signature().Recv() == nil && (fn.Name() == "Now" || fn.Name() == "Since" || fn.Name() == "Until")
	case "context":
		return fn.Name() == "Done" || fn.Name() == "Err"
	}
	return false
}

// fakeOf reports whether the sleep sits in a fake: a method (not a suite's
// Test or Setup method) or a func taking an *http.Request or
// http.ResponseWriter. It returns what the fake should block on instead.
func fakeOf(info *types.Info, stack []ast.Node) (string, bool) {
	const (
		handler = "r.Context().Done() or a channel the test closes"
		method  = "a channel the test closes (or ctx.Done() when it is given a context)"
	)
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit:
			if takesHTTP(info, n.Type) {
				return handler, true
			}
		case *ast.FuncDecl:
			if takesHTTP(info, n.Type) {
				return handler, true
			}
			if n.Recv != nil && !isSuiteMethod(n.Name.Name) {
				return method, true
			}
			return "", false
		}
	}
	return "", false
}

// isSuiteMethod reports whether a method is a testify suite's test or
// lifecycle hook, which runs as a test rather than standing in for a
// dependency.
func isSuiteMethod(name string) bool {
	for _, p := range []string{"Test", "Benchmark", "Setup", "TearDown", "Before", "After"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func takesHTTP(info *types.Info, ft *ast.FuncType) bool {
	for _, field := range ft.Params.List {
		t := types.Unalias(info.TypeOf(field.Type))
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		named, ok := t.(*types.Named)
		if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "net/http" {
			continue
		}
		if name := named.Obj().Name(); name == "Request" || name == "ResponseWriter" {
			return true
		}
	}
	return false
}

func callee(info *types.Info, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch f := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = f.Sel
	case *ast.Ident:
		id = f
	default:
		return nil
	}
	fn, _ := info.Uses[id].(*types.Func)
	return fn
}

func isSleep(info *types.Info, call *ast.CallExpr) bool {
	fn := callee(info, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "Sleep"
}
