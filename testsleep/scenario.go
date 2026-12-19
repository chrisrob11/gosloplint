package testsleep

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

const (
	scenarioMsg = FakeLatency + ": the delay is the scenario (a deadline or a TTL to run out), so the test waits it out in real time and " +
		"races it: make the duration a setting the test sets to milliseconds, or give the code a now func the test moves%s; " +
		"for a context that only has to be expired already, set a past deadline " +
		"(context.WithDeadline(ctx, time.Now().Add(-time.Second))) and drop the sleep"
	scenarioBubble = "when only Go's clock judges it, run the test inside synctest.Test, where the sleep is instant and exact"
	secondMsg      = Timestamp + ": a time.Sleep of just over a second only lets a clock of one-second resolution (a file's mtime, " +
		"a DATETIME column, Unix seconds) tick between two steps, so the test spends a second each run: set the times the code " +
		"compares explicitly (a timestamp field, a now func the test controls, os.Chtimes for a file); " + ownStamp
	overlapMsg = Wait + ": this time.Sleep lets the goroutine get under way before the next step, and the test waits for its end or its result further down, " +
		"so the two are meant to overlap: do not wait for the goroutine's end here, which would end the overlap or hang the test. Have it " +
		"close a channel once it is at the point the next step must meet (after its first pass, or from a hook in the code it runs), " +
		"and wait on that%s"
	blockedBubble = "when the goroutine blocks at that point by itself, " + goBubble
	startStopMsg  = Wait + ": time.Sleep between Start and Stop only gives the background work a moment to run, and the test checks " +
		"nothing of it: drop the sleep (Stop right after Start must be safe too), or wait on a signal the work gives (a first frame, " +
		"a channel) and assert on it"
)

// deadlineWords start the words of a name that holds how long until something
// runs out: a sleep for one is the scenario, not a wait for a result.
var deadlineWords = []string{"ttl", "timeout", "deadline", "expir", "lease"}

// namesDeadline reports whether the sleep's duration names a deadline,
// a TTL or a lease (ttl + 1500*time.Millisecond). A timeout another package
// declares (testutil.ApplyTimeout) is the longest a wait for something may
// take, not one this test set to run out.
func namesDeadline(pass *analysis.Pass, call *ast.CallExpr) bool {
	found := false
	ast.Inspect(call.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			obj := pass.TypesInfo.Uses[id]
			if obj == nil || obj.Pkg() != nil && obj.Pkg() != pass.Pkg && obj.Parent() == obj.Pkg().Scope() {
				return true
			}
			for _, word := range camel.Words(id.Name) {
				found = found || slices.ContainsFunc(deadlineWords, func(w string) bool {
					return strings.HasPrefix(strings.ToLower(word), w)
				})
			}
		}
		return !found
	})
	return found
}

// setsTheCode reports whether the sleep's duration reads a local that the
// test also uses elsewhere than in a sleep (h.tcpTimeout = idleTimeout): the
// test gave the code that timeout, and the sleep is a part of it.
func setsTheCode(info *types.Info, stack []ast.Node, call *ast.CallExpr) bool {
	top := topFunc(stack)
	if top == nil {
		return false
	}
	names := map[types.Object]bool{}
	ast.Inspect(call.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if obj := info.Uses[id]; obj != nil && obj.Pos() > top.Pos() && obj.Pos() < top.End() {
				names[obj] = true
			}
		}
		return true
	})
	found := false
	ast.Inspect(top.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && isSleep(info, c) {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && names[info.Uses[id]] {
			found = true
		}
		return !found
	})
	return found
}

// burnsDeadline reports whether the sleep uses up the last timeout the
// function it sits in set before it: a constant of half or more of
// context.WithTimeout's constant. A longer timeout is a bound on the whole
// test, and the sleep under it waits for something else.
func burnsDeadline(info *types.Info, stack []ast.Node, sleep *ast.CallExpr) bool {
	fn := innermostFunc(stack)
	d, ok := constantDuration(info, sleep.Args[0])
	if fn == nil || !ok {
		return false
	}
	var limit time.Duration
	ast.Inspect(fn, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && c.Pos() < sleep.Pos() && len(c.Args) == 2 {
			if f := callee(info, c); f != nil && f.Pkg() != nil && f.Pkg().Path() == "context" && f.Name() == "WithTimeout" {
				limit, _ = constantDuration(info, c.Args[1])
			}
		}
		_, lit := n.(*ast.FuncLit)
		return !lit || n == fn
	})
	return limit > 0 && 2*d >= limit
}

// constantDuration is the value of e, a constant duration.
func constantDuration(info *types.Info, e ast.Expr) (time.Duration, bool) {
	tv := info.Types[e]
	if tv.Value == nil {
		return 0, false
	}
	d, ok := constant.Int64Val(constant.ToInt(tv.Value))
	return time.Duration(d), ok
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

// overlaps reports whether the function waits, after the sleep and after
// some step that follows it, on the WaitGroup or channel of a goroutine
// started before the sleep: the sleep makes that step and the goroutine run
// at once, and is no wait for the goroutine's result.
func overlaps(info *types.Info, fn ast.Node, sleep *ast.CallExpr) bool {
	signals, step, found := map[types.Object]bool{}, token.NoPos, false
	waits := func(e ast.Expr, at token.Pos) {
		id, ok := ast.Unparen(e).(*ast.Ident)
		found = found || ok && signals[info.Uses[id]] && step.IsValid() && step < at
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return n == fn
		case *ast.DeferStmt:
			return false
		case *ast.GoStmt:
			if n.Pos() < sleep.Pos() {
				addSignals(info, n, signals)
			}
			return false
		case *ast.SelectStmt:
			for _, s := range n.Body.List {
				ast.Inspect(s.(*ast.CommClause), func(c ast.Node) bool {
					if u, ok := c.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
						waits(u.X, n.Pos())
					}
					return true
				})
			}
		case *ast.UnaryExpr:
			if n.Op == token.ARROW && n.Pos() > sleep.End() {
				waits(n.X, n.Pos())
			}
		case *ast.CallExpr:
			sel, isSel := n.Fun.(*ast.SelectorExpr)
			switch {
			case n.Pos() < sleep.Pos() && startsGo(n):
				addSignals(info, n, signals)
			case n.Pos() <= sleep.Pos():
			case isSel && sel.Sel.Name == "Wait" && len(n.Args) == 0:
				waits(sel.X, n.Pos())
			case !step.IsValid():
				step = n.Pos()
			}
		}
		return !found
	})
	return found
}

// addSignals adds each channel and sync.WaitGroup that n, the start of a
// goroutine, names.
func addSignals(info *types.Info, n ast.Node, signals map[types.Object]bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := info.Uses[id].(*types.Var); ok {
				_, isChan := v.Type().Underlying().(*types.Chan)
				signals[v] = isChan || strings.HasSuffix(types.TypeString(v.Type(), nil), "sync.WaitGroup")
			}
		}
		return true
	})
}

// secondWords say, in a comment on a sleep, that it waits for a coarse
// clock: "DATETIME is second-granular", "persisted at second resolution".
var secondWords = regexp.MustCompile(`(?i)resolution|granular|mtime|timestamp|creation time`)

// waitWords say, in a comment on a sleep, that it waits for something.
var waitWords = regexp.MustCompile(`(?i)\bwait(s|ing)? (for|until)\b`)

// saysItWaits reports whether a comment on the sleep's line or above it says
// that it waits for something to happen ("wait for the config to apply").
func saysItWaits(pass *analysis.Pass, file *ast.File, call *ast.CallExpr) bool {
	return commentedWith(pass, file, call.Pos(), waitWords)
}

// commentedWith reports whether a comment on the line of pos, or ending on
// the line above it, matches re.
func commentedWith(pass *analysis.Pass, file *ast.File, pos token.Pos, re *regexp.Regexp) bool {
	line := func(p token.Pos) int { return pass.Fset.Position(p).Line }
	at := line(pos)
	return slices.ContainsFunc(file.Comments, func(cg *ast.CommentGroup) bool {
		return (line(cg.Pos()) == at || line(cg.End()) == at-1) && re.MatchString(cg.Text())
	})
}

// letsSecondTick reports whether the sleep, a constant of just over one
// second (1.5 at most), waits for a clock of one-second resolution: a
// comment on its line or above it says so, on it or on another sleep as long
// in the test, or the statements around it make an older and a newer value.
// Any other sleep of a second waits for
// something, such as a port let go or an entry to expire.
func letsSecondTick(pass *analysis.Pass, file *ast.File, stack []ast.Node, call *ast.CallExpr) bool {
	d, ok := constantDuration(pass.TypesInfo, call.Args[0])
	if !ok || d <= time.Second || d > 1500*time.Millisecond {
		return false
	}
	said := false
	if top := topFunc(stack); top != nil {
		ast.Inspect(top, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok && !said && isSleep(pass.TypesInfo, c) {
				same, _ := constantDuration(pass.TypesInfo, c.Args[0])
				said = same == d && commentedWith(pass, file, c.Pos(), secondWords)
			}
			return !said
		})
	}
	if said {
		return true
	}
	list, i := neighbours(stack)
	return i > 0 && i+1 < len(list) && assigns(list[i-1], "old") && assigns(list[i+1], "new")
}

// assigns reports whether s assigns a variable whose name starts with
// prefix.
func assigns(s ast.Stmt, prefix string) bool {
	as, ok := s.(*ast.AssignStmt)
	return ok && slices.ContainsFunc(as.Lhs, func(l ast.Expr) bool {
		id, ok := l.(*ast.Ident)
		return ok && strings.HasPrefix(strings.ToLower(id.Name), prefix)
	})
}

// betweenStartAndStop reports whether the sleep is the statement between
// x.Start...() and x.Stop() or x.Close() on one receiver, with nothing
// after them in the block: a smoke test that the two run. With something
// after, the sleep may be what it checks (a timer's Duration).
func betweenStartAndStop(stack []ast.Node) bool {
	list, i := neighbours(stack)
	if i < 1 || i+2 != len(list) {
		return false
	}
	before, verbBefore := methodCall(list[i-1])
	after, verbAfter := methodCall(list[i+1])
	return before != "" && before == after && strings.HasPrefix(verbBefore, "Start") &&
		(verbAfter == "Stop" || verbAfter == "Close")
}

// neighbours is the statements of the block the sleep atop stack is a
// statement of, and its index there; nil, -1 when it is in none.
func neighbours(stack []ast.Node) ([]ast.Stmt, int) {
	if len(stack) < 3 {
		return nil, -1
	}
	stmt, ok := stack[len(stack)-2].(*ast.ExprStmt)
	block, ok2 := stack[len(stack)-3].(*ast.BlockStmt)
	if !ok || !ok2 {
		return nil, -1
	}
	return block.List, slices.Index(block.List, ast.Stmt(stmt))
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
