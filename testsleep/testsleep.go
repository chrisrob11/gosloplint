// Package testsleep defines an Analyzer that reports time.Sleep in a test
// file.
//
// A test that sleeps to wait for something is a flaky test: the sleep is too
// short on a loaded machine and too long everywhere else. Poll the condition
// with a deadline, wait on a signal the code gives, or, when the delay is
// what the test checks, run the test inside synctest.Test, where time.Sleep
// advances a fake clock and costs nothing.
//
// Reported, in _test.go files, each under the check whose fix fits it:
//   - poll: a sleep in a retry loop with no deadline and no count (for
//     !ready() { ... }): add a deadline, or use require.Eventually;
//   - wait: a sleep after the function started a goroutine, waiting for
//     its result: wait on a channel or sync.WaitGroup, or use synctest;
//   - fake-latency: one inside a method or an HTTP handler or round tripper
//     (a func taking an *http.Request or http.ResponseWriter), where a fake
//     simulates latency. Every test that uses the fake then waits in real
//     time; run the test in synctest or make the delay a field, or block on
//     the request's context or a channel the test closes. A method of a
//     test harness (a type holding a *testing.T) is not a fake;
//   - any other time.Sleep (the core case, with no category).
//
// Not reported, since each is already the idiomatic form or the sleep is
// the behaviour under test:
//   - a sleep in a synctest bubble: in a function that uses testing/synctest
//     (synctest.Test, synctest.Wait), or, in a file that imports it, in a
//     helper or method rather than a Test, Benchmark or Fuzz function. The
//     bubble's fake clock makes the sleep instant and deterministic;
//   - a sleep in a polling loop with a deadline: a for loop whose condition,
//     post statement or body calls time.Now, time.Since or time.Until,
//     receives from a chan time.Time (a timer, a ticker, time.After) or calls
//     a context's Done or Err. That is a hand-written require.Eventually;
//   - a sleep in a bounded poll: a counted loop (for i := 0; i < n; i++, or
//     for range n) that checks a condition and leaves (break, return, or a
//     test in its condition);
//   - a sleep in a Benchmark function: the simulated work being measured;
//   - a sleep in a function that calls os.Exit: a re-exec'd child process
//     modelling a slow program, which no clock in the test can fake;
//   - a sleep in a function that flushes (an http.Flusher's Flush): pacing a
//     stream, where the pace is the rate under test.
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

// The checks with a category of their own; the core case has none.
const (
	// FakeLatency is a sleep in a fake: a method or an HTTP handler.
	FakeLatency = "fake-latency"
	// Poll is a sleep in a retry loop with no deadline.
	Poll = "poll"
	// Wait is a sleep waiting for a goroutine the function started.
	Wait = "wait"
)

// Checks is every check with a category of its own; the core case has none.
var Checks = []string{FakeLatency, Poll, Wait}

// Analyzer reports a call to time.Sleep in a _test.go file.
var Analyzer = &analysis.Analyzer{
	Name: "testsleep",
	Doc:  "testsleep: report time.Sleep in a test file\n\nSleeping to wait for something makes a test slow and flaky. Poll the condition with a deadline, wait on a channel or sync.WaitGroup the code signals, or run a test of a timeout inside synctest.Test. Checks: poll (a retry loop with no deadline), wait (a sleep for a goroutine's result), fake-latency (a sleep in a fake, a method or HTTP handler). Sleeps in a synctest bubble, in a polling loop with a deadline or a count, in a benchmark, in a re-exec'd child process and pacing a flushed stream are not reported.",
	URL:  "https://github.com/chrisrob11/gosloplint#testsleep",
	Run:  run,
}

const (
	waitMsg = "time.Sleep waits a fixed time, not for the condition, so the test is slow when it passes and flaky on a loaded machine: " +
		"poll the condition with a deadline (require.Eventually, or a loop on time.Now), wait on a channel or sync.WaitGroup the code signals, " +
		"or, if the delay is what the test checks, run the test inside synctest.Test so it runs instantly and deterministically"
	pollMsg = Poll + ": time.Sleep in a retry loop with no deadline: if the condition never holds, the test hangs until go test's timeout " +
		"kills it, with no message saying what it waited for. Bound the loop with a deadline " +
		"(deadline := time.Now().Add(5 * time.Second); for time.Now().Before(deadline) { ... }) and t.Fatal after it, or use require.Eventually"
	goMsg = Wait + ": time.Sleep after starting a goroutine waits a fixed time for it, not for its result, so the test is slow when it " +
		"passes and flaky on a loaded machine: have the goroutine close a channel or call wg.Done and wait on that, " +
		"or run the test inside synctest.Test and call synctest.Wait, which returns once every goroutine in the bubble is blocked"
	fakeMsg = FakeLatency + ": time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: " +
		"when the delay is the scenario, run the test inside synctest.Test, where the sleep is instant and exact, " +
		"or make the delay a field only the tests that need it set; when the fake only has to hold, block on %s"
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
	info := pass.TypesInfo
	if bubbleFile && inBubble(info, stack) || sleepIsTheSubject(info, stack) {
		return
	}
	loop := loopAround(info, stack)
	if loop == bounded {
		return
	}
	if loop == unbounded {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Poll, Message: pollMsg})
		return
	}
	if fake, ok := fakeOf(info, stack); ok {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: fmt.Sprintf(fakeMsg, fake)})
		return
	}
	if startedGoroutine(stack, call.Pos()) {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Wait, Message: goMsg})
		return
	}
	pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: waitMsg})
}

// sleepIsTheSubject reports whether the sleep is the behaviour under test,
// not a wait: it sits in a Benchmark function (the simulated work being
// measured), in a function that calls os.Exit (a re-exec'd child process
// modelling a slow program), or in a function that flushes (pacing a
// stream, whose pace is the rate under test).
func sleepIsTheSubject(info *types.Info, stack []ast.Node) bool {
	top := topFunc(stack)
	if top == nil {
		return false
	}
	if top.Recv == nil && strings.HasPrefix(top.Name.Name, "Benchmark") || calls(info, top, "os", "Exit") {
		return true
	}
	fn := innermostFunc(stack)
	return fn != nil && callsMethod(fn, "Flush")
}

func innermostFunc(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return stack[i]
		}
	}
	return nil
}

// calls reports whether n calls the package-level function path.name.
func calls(info *types.Info, n ast.Node, path, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !found {
			fn := callee(info, call)
			found = fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == path && fn.Name() == name && fn.Signature().Recv() == nil
		}
		return !found
	})
	return found
}

// callsMethod reports whether n calls a method called name.
func callsMethod(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !found {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			found = ok && sel.Sel.Name == name
		}
		return !found
	})
	return found
}

// startedGoroutine reports whether the function holding the sleep starts
// a goroutine before it: the sleep waits for that goroutine's result.
func startedGoroutine(stack []ast.Node, sleep token.Pos) bool {
	fn := innermostFunc(stack)
	if fn == nil {
		return false
	}
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok && g.Pos() < sleep {
			found = true
		}
		_, lit := n.(*ast.FuncLit)
		return !found && (!lit || n == fn)
	})
	return found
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

// loopKind sorts the loops around a sleep in its own function.
type loopKind int

const (
	// noPoll: no loop, or one that repeats an action at a pace (a counted
	// loop that never leaves early, a range over data).
	noPoll loopKind = iota
	// unbounded: a retry loop with neither a deadline nor a count.
	unbounded
	// bounded: a loop that keeps a deadline, or counts its tries and
	// leaves when the condition holds.
	bounded
)

// loopAround sorts the loops around the sleep, up to its function. A loop
// keeps a deadline when it calls time.Now, time.Since or time.Until,
// receives from a chan time.Time, or calls a context's Done or Err.
func loopAround(info *types.Info, stack []ast.Node) loopKind {
	kind := noPoll
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return kind
		case *ast.ForStmt:
			switch {
			case keepsDeadline(info, n) || n.Post != nil && (n.Cond != nil && callsAny(info, n.Cond) || leaves(n.Body)):
				return bounded
			case n.Post == nil && waitsOn(info, n):
				kind = unbounded
			}
		case *ast.RangeStmt:
			if keepsDeadline(info, n) || isInteger(info.TypeOf(n.X)) && leaves(n.Body) {
				return bounded
			}
		}
	}
	return kind
}

// callsAny reports whether e calls a function or method, not a builtin or
// a conversion: a loop condition testing more than its own counter or data.
func callsAny(info *types.Info, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && !info.Types[call.Fun].IsType() && !info.Types[call.Fun].IsBuiltin() {
			found = true
		}
		return !found
	})
	return found
}

// waitsOn reports whether a loop with no count waits for a condition: its
// condition calls something (for !ready()), or a top-level if in its body
// that calls something only leaves (if done() { break }). A loop that
// drains its own data (for len(b) > 0) or runs until a stop channel paces
// work rather than polling.
func waitsOn(info *types.Info, loop *ast.ForStmt) bool {
	if loop.Cond != nil && callsAny(info, loop.Cond) {
		return true
	}
	for _, st := range loop.Body.List {
		ifs, ok := st.(*ast.IfStmt)
		if !ok || ifs.Else != nil || len(ifs.Body.List) != 1 || !callsAny(info, ifs.Cond) {
			continue
		}
		switch b := ifs.Body.List[0].(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BranchStmt:
			if b.Tok == token.BREAK {
				return true
			}
		}
	}
	return false
}

// leaves reports whether body can leave its loop early: a break or a
// return outside a function literal.
func leaves(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		case *ast.BranchStmt:
			found = found || n.Tok == token.BREAK || n.Tok == token.GOTO
		}
		return !found
	})
	return found
}

func isInteger(t types.Type) bool {
	b, ok := types.Unalias(t).Underlying().(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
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
			if n.Recv != nil && !isSuiteMethod(n.Name.Name) && !isHarness(info, n) {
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

// isHarness reports whether a method's receiver holds a *testing.T, B, F
// or a testing.TB: a test harness driving the code under test, not a fake
// standing in for one of its dependencies.
func isHarness(info *types.Info, fn *ast.FuncDecl) bool {
	if len(fn.Recv.List) == 0 {
		return false
	}
	t := types.Unalias(info.TypeOf(fn.Recv.List[0].Type))
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range st.Fields() {
		ft := types.Unalias(f.Type())
		if p, ok := ft.(*types.Pointer); ok {
			ft = types.Unalias(p.Elem())
		}
		if named, ok := ft.(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "testing" {
			switch named.Obj().Name() {
			case "T", "B", "F", "TB":
				return true
			}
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
