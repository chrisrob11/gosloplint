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
//     !ready() { ... }): add a deadline, or use require.Eventually; in a
//     goroutine, where t.Fatal cannot run, report through a channel;
//   - wait: a sleep after the function started a goroutine, waiting for
//     its result: wait on a channel or sync.WaitGroup, or use synctest. When
//     the function waits for its end further down, the sleep makes the two
//     overlap, and the goroutine is to say that it is under way;
//   - fake-latency: one inside a method or an HTTP handler or round tripper
//     (a func taking an *http.Request or http.ResponseWriter), where a fake
//     simulates latency. Every test that uses the fake then waits in real
//     time; run the test in synctest or make the delay a field, or block on
//     the request's context or a channel the test closes. So is a hook, a
//     func literal the test hands to the code under test. A method of a
//     test harness (a type holding or taking a *testing.T) is not a fake;
//   - timestamp: a constant sleep of at most 10ms in straight-line code,
//     which only lets the clock tick: set the times compared explicitly;
//   - window: a sleep before a check that passes while nothing has happened
//     (a count still 0, under a bound or "only" so high, a channel still empty), which
//     polling would pass at once: wait for a later event, then check;
//   - any other time.Sleep (the core case, with no category), with a message
//     of its own for one that spaces the passes of a loop; for one that
//     ends the test, wait for what it lets end, or delete it.
//
// synctest is offered only where the file's Go version has it (1.25), it is
// no integration test, neither the test nor the test helpers it calls use a
// real socket, process or database, and the package's own code does not dial
// out or run a process; and always with its precondition: everything the test
// calls stays in memory.
//
// Not reported, since each is already the idiomatic form or the sleep is
// the behaviour under test:
//   - a sleep in a synctest bubble: in a function that uses testing/synctest
//     (synctest.Test, synctest.Wait), or, in a file that imports it, in a
//     helper or method rather than a Test, Benchmark or Fuzz function. The
//     bubble's fake clock makes the sleep instant and deterministic;
//   - a sleep in a polling loop with a deadline (time.Now, a timer's
//     channel, a context's Done), a hand-written require.Eventually, or in a
//     counted loop that checks a condition and leaves;
//   - the pace of a load loop in a goroutine, which what it calls ends, and
//     of a slow reader (for sc.Scan()); a sleep for a time the server gave;
//   - a sleep in a fake for a duration read from a field, a parameter or a
//     local of the test around it: the delay is already a setting;
//   - a sleep for a random duration (jitter), or for one the test's own bound
//     names (if took < delay): the delay is what is measured;
//   - a sleep over a window the test measures (start := time.Now() before it,
//     time.Since(start) after it): the check scales with the time that passed;
//   - a sleep for a fraction of a timeout the test gives the code, in a test
//     with a real socket: the delay is the setting, and no clock can be faked;
//   - a bare for { time.Sleep(d) }, parking a helper process, a sleep that
//     ends a test run only when an environment variable asks for it (a child
//     process another test kills), and one implementing a testscript command;
//   - outside a loop, goroutine or fake, a sleep in a test that runs only
//     with credentials for a remote service;
//   - a sleep in a Benchmark function: the simulated work being measured;
//   - a sleep in a function that calls os.Exit: a re-exec'd child process
//     modelling a slow program, which no clock in the test can fake;
//   - a sleep in a function that flushes (an http.Flusher's Flush): pacing a
//     stream, where the pace is the rate under test.
package testsleep

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"time"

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
	// Timestamp is a sleep of a few milliseconds in straight-line test
	// code: it only lets the clock tick between two steps.
	Timestamp = "timestamp"
	// Window is a sleep before a check that passes while nothing has
	// happened: a count still 0, a channel still empty.
	Window = "window"
)

// Checks is every check with a category of its own; the core case has none.
var Checks = []string{FakeLatency, Poll, Timestamp, Wait, Window}

// maxTick is the longest constant sleep judged a clock tick: too short to
// wait for anything real, long enough to make two timestamps differ.
const maxTick = 10 * time.Millisecond

// Analyzer reports a call to time.Sleep in a _test.go file.
var Analyzer = &analysis.Analyzer{
	Name: "testsleep",
	Doc:  "testsleep: report time.Sleep in a test file\n\nSleeping to wait for something makes a test slow and flaky. Poll the condition with a deadline, wait on a channel or sync.WaitGroup the code signals, or run a test of a timeout inside synctest.Test. Checks: poll (a retry loop with no deadline), wait (a sleep for a goroutine's result), fake-latency (a sleep in a fake, a method or HTTP handler), timestamp (a sleep of a few milliseconds that only lets the clock tick), window (a sleep before a check that passes while nothing has happened). Sleeps in a synctest bubble, in a polling loop with a deadline or a count, in a benchmark, in a re-exec'd child process, pacing a flushed stream, blocking forever, in a fake whose delay is a field or a parameter, over a window the test measures, in a testscript command and in a test of a remote service are not reported.",
	URL:  "https://github.com/chrisrob11/gosloplint#testsleep",
	Run:  run,
}

// Messages. An %s takes what bubble adds: the offer of synctest.Test, only
// where the test may use it.
const (
	waitMsg = "time.Sleep waits a fixed time, not for the condition, so the test is slow and, on a loaded machine, flaky: " +
		"poll the condition with a deadline (a loop on time.Now, or require.Eventually where the module already uses testify), or wait on a " +
		"channel or sync.WaitGroup the code signals%s. When the test cannot see that state, " + seam + ". " + notHappen +
		". When the delay is the scenario (slow work, a peer held open), keep it in a named constant"
	pollMsg = Poll + ": time.Sleep in a retry loop with no deadline: if the condition never holds, the test hangs until go test's timeout " +
		"kills it, with no message saying what it waited for. Bound the loop with a deadline " +
		"(deadline := time.Now().Add(5 * time.Second); for time.Now().Before(deadline) { ... }) and t.Fatal after it, " +
		"or use require.Eventually where the module already uses testify"
	pollGoMsg = Poll + ": time.Sleep in a retry loop with no deadline, in a goroutine: if the condition never holds, the goroutine spins " +
		"until go test's timeout kills the test, and t.Fatal cannot end it from here, since FailNow must run on the test's goroutine. " +
		"Bound the loop with a deadline and report through a channel the test goroutine waits on " +
		"(errc <- fmt.Errorf(\"not ready after %v\", d); return), or call t.Error and return"
	goMsg = Wait + ": time.Sleep after starting a goroutine waits a fixed time for it, not for its result, so the test is slow when it " +
		"passes and flaky on a loaded machine: have the goroutine close a channel or call wg.Done and wait on that%s. " +
		"When it waits for a state inside the code (a lock taken), " + seam + ". " + notHappen
	paceMsg = "time.Sleep spaces the passes of a loop by a fixed time. When a pass needs what the last one caused, poll for that with a " +
		"deadline. When the passes only need times that differ, set the times the code compares (a timestamp field, a now func, " +
		"os.Chtimes for a file). When the pace is the scenario (load, faults on a schedule), keep it, name it in a constant, and have no " +
		"check depend on one sleep being long enough"
	fileMsg = Timestamp + ": this time.Sleep before a file is written gives the file a later mtime, so the test depends on the filesystem's " +
		"clock: write the file at once and set its mtime past the last one with os.Chtimes; if it waits for something to start " +
		"(a file watcher), wait on a signal from that instead"
	windowMsg = Window + ": the check after this time.Sleep passes while nothing has happened, so polling it would pass at once, and a slow " +
		"machine hides a failure. When the count must stay where it is, send a later event through the same path, wait for that one " +
		"with a deadline, then check%s; with no later event to send, wait on a hook or a count of tries that shows the code got that far, " +
		"then check; when it must come down to this value, poll it with a deadline"
	delayMsg = "time.Sleep in a goroutine puts %[1]s off by a fixed time, so on a loaded machine it comes before the code under test waits for it, " +
		"or long after: call %[1]s from a point that code reaches mid-wait (a hook, or the first call a fake of its dependency gets), or, when the code must " +
		"also cope with it having come first, before the call; with neither at hand, and only the end of a context to cause, give the code " +
		"context.WithTimeout(ctx, d)%[2]s"
	tickMsg = Timestamp + ": a time.Sleep of a few milliseconds only lets the clock tick between two steps, so the test depends on the " +
		"clock's resolution: set the times the code compares (a timestamp field, a now func the test controls, os.Chtimes for a file), " +
		"also for a TTL that must run out; " + ownStamp + "; if it waits for something to happen, wait on that instead"
	fakeMsg = FakeLatency + ": time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: " +
		"when it holds calls so that they overlap, block each on a channel closed once as many as the test expects are in, or a deadline " +
		"has passed%s; when it only has to hang, block on %s; when the delay is the scenario, %s"
	holdMsg = FakeLatency + ": this handler sleeps against a client's timeout: when the client is meant to give up, read the body " +
		"(io.Copy(io.Discard, r.Body); the server sees a hang-up only after that) and block on r.Context().Done(), which returns " +
		"as soon as the client hangs up; when the client is meant to outlast the sleep, keep the reply and " + nameDelay +
		"; synctest cannot help either, as it does not advance time past a goroutine blocked on a real socket"
	lastMsg = "time.Sleep is the last statement of the test, and nothing after it checks what happened meanwhile. If it lets something " +
		"end before the test returns (a goroutine that logs to t, a child process, a writer in a directory the test removes), " +
		"wait for that itself (the code's Stop, a channel, wg.Wait, cmd.Wait); if not, delete it"
)

// Clauses several messages share.
const (
	ownStamp  = "when the code stamps its own times and takes none, loop until time.Now(), cut to the precision it keeps, is after the last one"
	nameDelay = "name it in the test and set it from the timeout it is measured against (delay := timeout / 4)"
	setDelay  = "make it a field or parameter only the tests that need it set, as short as they can bear"
	slowPeer  = "; when it slows a consumer so that work queues up, block its first call on a channel until the test has sent all the queue takes"
	seam      = "have the code report it through a hook the test sets"
	// notHappen is for a sleep that shows that nothing comes: polling for
	// that would pass at once.
	notHappen = "To show that something does not happen, do not poll: wait for a later event on the same path, then check"
)

// What bubble offers beside each message's own fix: the test inside
// synctest.Test.
const (
	waitBubble = "if the delay is what the test checks, run the test inside synctest.Test, where time.Sleep is instant and deterministic"
	goBubble   = "run the test inside synctest.Test and call synctest.Wait, which returns once every goroutine in the bubble is blocked"
	nowBubble  = "run the test inside synctest.Test, where the sleep is instant and every goroutine has run up to it"
)

// testOfTimeout reports whether the test function the sleep sits in is
// named for a timeout or a deadline (TestSendWebhookTimeout): its handler
// sleeps so the client gives up.
func testOfTimeout(stack []ast.Node) bool {
	top := topFunc(stack)
	if top == nil || top.Recv != nil || !strings.HasPrefix(top.Name.Name, "Test") {
		return false
	}
	name := strings.ToLower(top.Name.Name)
	return strings.Contains(name, "timeout") || strings.Contains(name, "deadline")
}

// outlastsTimeout reports whether the sleep's duration names a timeout
// (remoteScopesTimeout + 500*time.Millisecond, client.Timeout*2): a
// handler made to outlast the client's deadline.
func outlastsTimeout(call *ast.CallExpr) bool {
	found := false
	ast.Inspect(call.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && strings.Contains(strings.ToLower(id.Name), "timeout") {
			found = true
		}
		return !found
	})
	return found
}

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
	if bubbleFile && inBubble(info, stack) || sleepIsTheSubject(info, stack) || blocksForever(stack) {
		return
	}
	loop := loopAround(info, stack)
	if loop == bounded || pacesLoad(info, stack) || measuredAgainst(info, stack, call) || randomDelay(call) {
		return
	}
	if loop == unbounded {
		msg := pollMsg
		if inGoroutine(stack) {
			msg = pollGoMsg
		}
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Poll, Message: msg})
		return
	}
	if fake, ok := fakeOf(pass, stack); ok {
		handler := strings.Contains(fake, "r.Context()")
		switch {
		case handler && setsTimeout(info, stack, call):
		case handler && outlastsTimeout(call):
			pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: holdMsg})
		case delayIsSet(info, stack, call):
		case handler && testOfTimeout(stack):
			pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: holdMsg})
		default:
			slow, delay := "", setDelay
			if !handler { // a handler usually sits behind a real socket
				slow = slowPeer
			}
			if ownHandler(stack) {
				delay = nameDelay
			}
			pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: fmt.Sprintf(fakeMsg, slow, fake, delay)})
		}
		return
	}
	if measuresWindow(info, stack) {
		return
	}
	if endsTest(stack) && !remoteOnly(info, stack) {
		if onRequest(info, topFunc(stack)) {
			return
		}
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: lastMsg})
		return
	}
	if what := delayedCall(stack); what != "" {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: fmt.Sprintf(delayMsg, what, bubble(pass, stack, waitBubble))})
		return
	}
	file := stack[0].(*ast.File)
	if namesDeadline(pass, call) && !saysItWaits(pass, file, call) {
		if servedDelay(info, stack, call) || !mayBubble(pass, stack) && setsTheCode(info, stack, call) {
			return
		}
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: fmt.Sprintf(scenarioMsg, bubble(pass, stack, scenarioBubble))})
		return
	}
	if !inGoroutine(stack) && opensWindow(info, stack) {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Window, Message: fmt.Sprintf(windowMsg, bubble(pass, stack, nowBubble))})
		return
	}
	if pacesLoop(stack) {
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: paceMsg})
		return
	}
	if startedGoroutine(stack, call.Pos()) {
		if overlaps(info, innermostFunc(stack), call) {
			pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Wait, Message: fmt.Sprintf(overlapMsg, bubble(pass, stack, blockedBubble))})
			return
		}
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Wait, Message: fmt.Sprintf(goMsg, bubble(pass, stack, goBubble))})
		return
	}
	if remoteOnly(info, stack) {
		return
	}
	switch {
	case burnsDeadline(info, stack, call):
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: FakeLatency, Message: fmt.Sprintf(scenarioMsg, bubble(pass, stack, scenarioBubble))})
		return
	case betweenStartAndStop(stack):
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Wait, Message: startStopMsg})
		return
	case clockTick(info, stack, call):
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Timestamp, Message: tickMsg})
		return
	case !inGoroutine(stack) && beforeWrite(pass, stack, call):
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Timestamp, Message: fileMsg})
		return
	case !inGoroutine(stack) && letsSecondTick(pass, file, stack, call):
		pass.Report(analysis.Diagnostic{Pos: call.Pos(), Category: Timestamp, Message: secondMsg})
		return
	}
	pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: fmt.Sprintf(waitMsg, bubble(pass, stack, waitBubble))})
}

// blocksForever reports whether the sleep is the whole body of a bare
// for {}: a helper process parking its main goroutine while keeping a
// timer pending, not a wait for anything.
func blocksForever(stack []ast.Node) bool {
	n := len(stack)
	if n < 4 {
		return false
	}
	_, isStmt := stack[n-2].(*ast.ExprStmt)
	body, isBlock := stack[n-3].(*ast.BlockStmt)
	loop, isFor := stack[n-4].(*ast.ForStmt)
	return isStmt && isBlock && isFor && len(body.List) == 1 && loop.Init == nil && loop.Cond == nil && loop.Post == nil
}

// inGoroutine reports whether the innermost function holding the sleep is
// a function literal started with go, or by an errgroup's Go.
func inGoroutine(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 2; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl:
			return false
		case *ast.FuncLit:
			return startedFunc(stack, i)
		}
	}
	return false
}

// delayIsSet reports whether the sleep waits for a time its tests choose:
// its duration reads a struct field, a parameter, or a local or constant a
// function literal captures from the test around it, directly or through the locals
// it is computed from. That is already the setting the message would ask
// for.
func delayIsSet(info *types.Info, stack []ast.Node, call *ast.CallExpr) bool {
	top := topFunc(stack)
	inner := innermostFunc(stack)
	if top == nil || inner == nil {
		return false
	}
	return readsSetting(info, top, inner, call.Args[0], map[types.Object]bool{})
}

// readsSetting reports whether e, in the function inner of top, reads a
// field, a parameter or a captured local.
func readsSetting(info *types.Info, top *ast.FuncDecl, inner ast.Node, e ast.Expr, seen map[types.Object]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			s := info.Selections[x]
			found = s != nil && s.Kind() == types.FieldVal
		case *ast.Ident:
			if c, ok := info.Uses[x].(*types.Const); ok && top.Pos() < c.Pos() && c.Pos() < inner.Pos() {
				found = true // a constant the test around it names
			}
			v, ok := info.Uses[x].(*types.Var)
			if !ok || v.IsField() || seen[v] || v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
				return true
			}
			seen[v] = true
			captured := v.Pos() < inner.Pos() || v.Pos() >= inner.End()
			values := assigned(info, top.Body, v)
			found = captured || len(values) == 0
			for _, val := range values {
				found = found || readsSetting(info, top, inner, val, seen)
			}
		}
		return !found
	})
	return found
}

// assigned returns the values body assigns to v.
func assigned(info *types.Info, body *ast.BlockStmt, v types.Object) []ast.Expr {
	var out []ast.Expr
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			if id, ok := l.(*ast.Ident); ok && info.ObjectOf(id) == v {
				switch len(as.Rhs) {
				case len(as.Lhs):
					out = append(out, as.Rhs[i])
				case 1:
					out = append(out, as.Rhs[0])
				}
			}
		}
		return true
	})
	return out
}

// remoteOnly reports whether the test holding the sleep runs only with
// credentials for a remote service: it calls a skip helper named for them
// (SkipWithoutTenantAccessToken), or skips when an environment variable
// named for them is unset. Against a real remote API there is no clock to
// fake and often nothing to poll.
func remoteOnly(info *types.Info, stack []ast.Node) bool {
	top := topFunc(stack)
	if top == nil || top.Body == nil {
		return false
	}
	found := false
	ast.Inspect(top.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			fn := callee(info, x)
			found = fn != nil && fn.Signature().Recv() == nil && strings.HasPrefix(fn.Name(), "Skip") && namesCredential(fn.Name())
		case *ast.IfStmt:
			found = (readsCredentialEnv(info, x.Init) || readsCredentialEnv(info, x.Cond)) &&
				(callsMethod(x.Body, "Skip") || callsMethod(x.Body, "Skipf") || callsMethod(x.Body, "SkipNow"))
		}
		return !found
	})
	return found
}

// namesCredential reports whether name speaks of a credential for a
// remote service.
func namesCredential(name string) bool {
	l := strings.ToLower(name)
	for _, w := range []string{"token", "credential", "creds", "apikey", "api_key", "secret", "tenant", "account", "login"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// readsCredentialEnv reports whether n, an if's init or condition, calls
// os.Getenv or os.LookupEnv with a constant name that speaks of a
// credential.
func readsCredentialEnv(info *types.Info, n ast.Node) bool {
	if n == nil {
		return false
	}
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		fn := callee(info, call)
		tv := info.Types[call.Args[0]]
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "os" && (fn.Name() == "Getenv" || fn.Name() == "LookupEnv") &&
			tv.Value != nil && tv.Value.Kind() == constant.String {
			found = namesCredential(constant.StringVal(tv.Value))
		}
		return !found
	})
	return found
}

// clockTick reports whether the sleep is a constant of at most maxTick in
// straight-line code: no loop around it in its function, which is not a
// goroutine. That only makes the clock tick between the steps around it.
func clockTick(info *types.Info, stack []ast.Node, call *ast.CallExpr) bool {
	if len(call.Args) != 1 || inGoroutine(stack) {
		return false
	}
	tv := info.Types[call.Args[0]]
	if tv.Value == nil {
		return false
	}
	d, ok := constant.Int64Val(constant.ToInt(tv.Value))
	if !ok || d <= 0 || d > int64(maxTick) {
		return false
	}
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl:
			return true
		case *ast.FuncLit:
			return !callback(info, stack, i)
		case *ast.ForStmt, *ast.RangeStmt:
			return false
		}
	}
	return true
}

// callback reports whether the function literal at stack[i] is handed to a
// call other than a subtest's Run: code under test calls it, often
// concurrently, and a short sleep there simulates work, not a clock tick.
func callback(info *types.Info, stack []ast.Node, i int) bool {
	call, ok := stack[i-1].(*ast.CallExpr)
	if !ok || !slices.Contains(call.Args, stack[i].(ast.Expr)) {
		return false
	}
	fn := callee(info, call)
	return fn == nil || fn.Name() != "Run" || fn.Pkg() == nil || fn.Pkg().Path() != "testing"
}

// sleepIsTheSubject reports whether the sleep is the behaviour under test,
// not a wait: it sits in a Benchmark function (the simulated work being
// measured), in a function that calls os.Exit (a re-exec'd child process
// modelling a slow program), or in a function that flushes (pacing a
// stream, whose pace is the rate under test).
func sleepIsTheSubject(info *types.Info, stack []ast.Node) bool {
	if inScriptCommand(info, stack) {
		return true
	}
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

// inScriptCommand reports whether a function holding the sleep takes a
// *testscript.TestScript: it implements a testscript command, such as
// sleep, whose waiting is what the script asked for.
func inScriptCommand(info *types.Info, stack []ast.Node) bool {
	for _, n := range stack {
		var ft *ast.FuncType
		switch f := n.(type) {
		case *ast.FuncLit:
			ft = f.Type
		case *ast.FuncDecl:
			ft = f.Type
		default:
			continue
		}
		for _, field := range ft.Params.List {
			p, ok := types.Unalias(info.TypeOf(field.Type)).(*types.Pointer)
			if !ok {
				continue
			}
			if named, ok := types.Unalias(p.Elem()).(*types.Named); ok && named.Obj().Name() == "TestScript" &&
				named.Obj().Pkg() != nil && strings.HasSuffix(named.Obj().Pkg().Path(), "testscript") {
				return true
			}
		}
	}
	return false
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
	lastGo := token.NoPos
	ast.Inspect(fn, func(n ast.Node) bool {
		if n == nil || n.Pos() >= sleep {
			return false
		}
		call, isCall := n.(*ast.CallExpr)
		if _, isGo := n.(*ast.GoStmt); isGo || isCall && startsGo(call) {
			lastGo = n.Pos()
		}
		_, lit := n.(*ast.FuncLit)
		return !lit || n == fn
	})
	return lastGo.IsValid() && !joined(fn, lastGo, sleep)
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
		case *ast.FuncLit:
			if kind == unbounded && givenATimeout(info, stack[:i], n) {
				return bounded
			}
			return kind
		case *ast.FuncDecl:
			return kind
		case *ast.ForStmt:
			c := n.Post != nil || countsInBody(info, n)
			switch {
			case keepsDeadline(info, n) || c && (n.Cond != nil && callsAny(info, n.Cond) || leaves(n.Body)):
				return bounded
			case !c && waitsOn(info, n):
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

// givenATimeout reports whether lit is handed, with a duration, to a function
// that runs it: ExecuteWithTimeout(t, 10*time.Second, func() { ... }) bounds
// every loop in it. time.AfterFunc's duration is when lit starts.
func givenATimeout(info *types.Info, above []ast.Node, lit *ast.FuncLit) bool {
	if len(above) == 0 {
		return false
	}
	call, ok := above[len(above)-1].(*ast.CallExpr)
	if !ok || call.Fun == lit {
		return false
	}
	if fn := callee(info, call); fn == nil || fn.Pkg() != nil && fn.Pkg().Path() == "time" {
		return false
	}
	return slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
		t := info.TypeOf(a)
		return t != nil && types.TypeString(t, nil) == "time.Duration"
	})
}

// countsInBody reports whether loop counts its tries in its body: its
// condition compares a variable (attempt < 3) that the body steps by one
// (attempt++). A total grown by what each pass handled (sent += n) paces
// data, not tries.
func countsInBody(info *types.Info, loop *ast.ForStmt) bool {
	bin, ok := ast.Unparen(loop.Cond).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	switch bin.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ, token.NEQ:
	default:
		return false
	}
	var counters []types.Object
	for _, side := range []ast.Expr{bin.X, bin.Y} {
		if id, ok := ast.Unparen(side).(*ast.Ident); ok && info.Uses[id] != nil {
			counters = append(counters, info.Uses[id])
		}
	}
	steps := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && slices.Contains(counters, info.Uses[id])
	}
	found := false
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IncDecStmt:
			found = found || steps(x.X)
		case *ast.AssignStmt:
			one := len(x.Rhs) == 1 && info.Types[x.Rhs[0]].Value != nil && info.Types[x.Rhs[0]].Value.String() == "1"
			found = found || (x.Tok == token.ADD_ASSIGN || x.Tok == token.SUB_ASSIGN) && one && steps(x.Lhs[0])
		}
		return !found
	})
	return found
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
// condition calls something (for !ready()), a top-level if in its body
// that calls something only leaves (if done() { break }), or its body ends
// by leaving it, so that only a retry goes round (if busy { sleep; continue
// }; break). A loop that
// drains its own data (for len(b) > 0) or runs until a stop channel paces
// work rather than polling.
func waitsOn(info *types.Info, loop *ast.ForStmt) bool {
	if loop.Cond != nil && callsAny(info, loop.Cond) {
		return true
	}
	if n := len(loop.Body.List); n > 0 {
		switch last := loop.Body.List[n-1].(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BranchStmt:
			if last.Tok == token.BREAK {
				return true
			}
		}
	}
	for _, st := range loop.Body.List {
		ifs, ok := st.(*ast.IfStmt)
		if !ok || ifs.Else != nil || len(ifs.Body.List) != 1 || !callsAny(info, ifs.Cond) && (loop.Cond != nil || !testsRead(info, loop, ifs.Cond)) {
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

// testsRead reports whether cond compares a value the body of loop declares, a
// count it has just read (if n > 0 { return }), not an error or a flag.
func testsRead(info *types.Info, loop *ast.ForStmt, cond ast.Expr) bool {
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || info.Types[bin.Y].IsNil() {
		return false
	}
	id, ok := ast.Unparen(bin.X).(*ast.Ident)
	if !ok {
		return false
	}
	obj := info.Uses[id]
	return obj != nil && loop.Body.Pos() < obj.Pos() && obj.Pos() < loop.Body.End()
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
// Test or Setup method, nor one given a *testing.T), a func taking an
// *http.Request or http.ResponseWriter, or a hook the test hands to the code
// under test. It returns what the fake should block on instead.
func fakeOf(pass *analysis.Pass, stack []ast.Node) (string, bool) {
	info := pass.TypesInfo
	const (
		handler = "a channel the test closes, or r.Context().Done() once the body is read"
		method  = "a channel the test closes (or ctx.Done() when it is given a context)"
	)
	inner := innermostFunc(stack)
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit:
			if takesHTTP(info, n.Type) {
				return handler, true
			}
			if n == inner && !takesTesting(info, n.Type) && handedToCode(pass, stack, i) {
				return "a channel the test closes", true
			}
			if fakeHandler(info, stack, i, n) {
				return "ctx.Done() or a channel the test closes", true
			}
		case *ast.FuncDecl:
			if takesHTTP(info, n.Type) {
				return handler, true
			}
			if n.Recv != nil && !isSuiteMethod(n.Name.Name) && !isHarness(info, n) && !takesTesting(info, n.Type) {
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
