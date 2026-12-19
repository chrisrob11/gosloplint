package testsleep

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
	"time"
)

const (
	scenarioMsg = FakeLatency + ": the delay is the scenario (a deadline or a TTL to run out), so the test waits it out in real time and " +
		"races it: when only Go's clock judges it, run the test inside synctest.Test, where the sleep is instant and exact; " +
		"when something else judges it (a database's clock, a server), make the duration a setting the test sets to milliseconds, " +
		"or give the code a now the test moves"
	secondMsg = Timestamp + ": a time.Sleep of just over a second only lets a clock of one-second resolution (a file's mtime, " +
		"a DATETIME column, Unix seconds) tick between two steps, so the test spends a second each run: set the times the code " +
		"compares explicitly (a timestamp field, a now func the test controls, os.Chtimes for a file)"
	startStopMsg = Wait + ": time.Sleep between Start and Stop only gives the background work a moment to run, and the test checks " +
		"nothing of it: drop the sleep (Stop right after Start must be safe too), or wait on a signal the work gives (a first frame, " +
		"a channel) and assert on it"
)

// deadlineWords are words of a name that holds how long until something
// runs out: a sleep for one is the scenario, not a wait for a result.
var deadlineWords = []string{"ttl", "timeout", "deadline", "expir", "lease"}

// namesDeadline reports whether the sleep's duration names a deadline,
// a TTL or a lease (ttl + 1500*time.Millisecond).
func namesDeadline(call *ast.CallExpr) bool {
	found := false
	ast.Inspect(call.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			name := strings.ToLower(id.Name)
			for _, w := range deadlineWords {
				found = found || strings.Contains(name, w)
			}
		}
		return !found
	})
	return found
}

// deadlineBefore reports whether the function the sleep sits in sets a
// deadline before it, with context.WithTimeout or context.WithDeadline:
// the sleep burns it, so the next step runs out of time.
func deadlineBefore(info *types.Info, stack []ast.Node, sleep token.Pos) bool {
	fn := innermostFunc(stack)
	if fn == nil {
		return false
	}
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && c.Pos() < sleep {
			if f := callee(info, c); f != nil && f.Pkg() != nil && f.Pkg().Path() == "context" &&
				(f.Name() == "WithTimeout" || f.Name() == "WithDeadline") {
				found = true
			}
		}
		_, lit := n.(*ast.FuncLit)
		return !found && (!lit || n == fn)
	})
	return found
}

// joined reports whether, after the last go statement before the sleep,
// the function waits for what it started: a Wait call (wg.Wait(),
// g.Wait()) or a receive (<-done) as a statement of its own. A sleep after
// that waits for nothing the goroutines do.
func joined(fn ast.Node, lastGo, sleep token.Pos) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if s, ok := n.(*ast.ExprStmt); ok && s.Pos() > lastGo && s.End() < sleep {
			switch x := ast.Unparen(s.X).(type) {
			case *ast.UnaryExpr:
				found = found || x.Op == token.ARROW
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				found = found || ok && sel.Sel.Name == "Wait" && len(x.Args) == 0
			}
		}
		_, lit := n.(*ast.FuncLit)
		return !found && (!lit || n == fn)
	})
	return found
}

// justOverASecond reports whether the sleep is a constant of one to two
// seconds, as a test waits for a clock of one-second resolution to tick.
func justOverASecond(info *types.Info, call *ast.CallExpr) bool {
	tv := info.Types[call.Args[0]]
	if tv.Value == nil {
		return false
	}
	d, ok := constant.Int64Val(constant.ToInt(tv.Value))
	return ok && d > int64(time.Second) && d <= int64(2*time.Second)
}

// betweenStartAndStop reports whether the sleep is the statement between
// x.Start...() and x.Stop() or x.Close() on one receiver: a smoke test
// that the two run, which no sleep makes surer.
func betweenStartAndStop(stack []ast.Node, call *ast.CallExpr) bool {
	if len(stack) < 3 {
		return false
	}
	stmt, ok := stack[len(stack)-2].(*ast.ExprStmt)
	block, ok2 := stack[len(stack)-3].(*ast.BlockStmt)
	if !ok || !ok2 || stmt.X != call {
		return false
	}
	for i, s := range block.List {
		if s != stmt || i == 0 || i+1 == len(block.List) {
			continue
		}
		before, verbBefore := methodCall(block.List[i-1])
		after, verbAfter := methodCall(block.List[i+1])
		return before != "" && before == after && strings.HasPrefix(verbBefore, "Start") &&
			(verbAfter == "Stop" || verbAfter == "Close")
	}
	return false
}

// methodCall is the receiver, as written, and the method of a statement
// that is a call of a method with no arguments.
func methodCall(s ast.Stmt) (string, string) {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return "", ""
	}
	c, ok := es.X.(*ast.CallExpr)
	if !ok || len(c.Args) != 0 {
		return "", ""
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	return types.ExprString(sel.X), sel.Sel.Name
}

// fakeHandler reports whether lit, a function literal the test hands to
// the code under test rather than calls or starts itself, takes a
// context.Context and returns a result: a fake handler
// (func(ctx context.Context, req any) (any, error)).
func fakeHandler(info *types.Info, stack []ast.Node, i int, lit *ast.FuncLit) bool {
	if lit.Type.Results.NumFields() == 0 || i == 0 {
		return false
	}
	if c, ok := stack[i-1].(*ast.CallExpr); ok && c.Fun == lit {
		return false
	}
	for _, f := range lit.Type.Params.List {
		if n, ok := types.Unalias(info.TypeOf(f.Type)).(*types.Named); ok && n.Obj().Pkg() != nil &&
			n.Obj().Pkg().Path() == "context" && n.Obj().Name() == "Context" {
			return true
		}
	}
	return false
}
