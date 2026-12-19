package testsleep

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// windowReach is how many statements after the sleep may come before the
// check it opens a window for: reading the count, releasing a gate.
const windowReach = 4

// opensWindow reports whether the first check after the sleep passes while
// nothing has happened, so that polling it would pass at once: a count that
// must be 0 or at most a bound, or that the failure says must be the only
// one, an atomic flag that must not be set, a channel nothing may arrive on.
func opensWindow(info *types.Info, stack []ast.Node) bool {
	list, i := neighbours(stack)
	if i < 0 {
		return false
	}
	counts := map[types.Object]bool{}
	for _, s := range list[i+1 : min(len(list), i+1+windowReach)] {
		if as, ok := s.(*ast.AssignStmt); ok {
			recordLoads(info, as, counts)
			continue
		}
		if sel, ok := s.(*ast.SelectStmt); ok {
			return arrivalFails(sel)
		}
		if ifs, ok := s.(*ast.IfStmt); ok && fails(ifs.Body) {
			if as, ok := ifs.Init.(*ast.AssignStmt); ok {
				recordLoads(info, as, counts)
			}
			return exceeds(info, ifs.Cond, counts) || staysPut(info, ifs, counts)
		}
		if es, ok := s.(*ast.ExprStmt); ok {
			if call, ok := es.X.(*ast.CallExpr); ok {
				if w, isCheck := assertsNothing(info, call, counts); isCheck {
					return w
				}
			}
		}
	}
	return false
}

// recordLoads adds to counts the variables as sets to the Load of an
// atomic, or to another count read from the code.
func recordLoads(info *types.Info, as *ast.AssignStmt, counts map[types.Object]bool) {
	if len(as.Lhs) != len(as.Rhs) {
		return
	}
	for j, l := range as.Lhs {
		if id, ok := l.(*ast.Ident); ok && (isLoad(info, as.Rhs[j]) || isCount(info, as.Rhs[j])) {
			counts[info.ObjectOf(id)] = true
		}
	}
}

// isLoad reports whether e reads an atomic: n.Load(), atomic.LoadInt32(&n).
func isLoad(info *types.Info, e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := callee(info, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "sync/atomic" && strings.HasPrefix(fn.Name(), "Load")
}

// isCount reports whether e reads a whole number from the code under test:
// a call that returns one, or the length of what a call returns.
func isCount(info *types.Info, e ast.Expr) bool {
	b, ok := types.Unalias(info.TypeOf(e)).(*types.Basic)
	call, isCall := ast.Unparen(e).(*ast.CallExpr)
	if !ok || !isCall || b.Info()&types.IsInteger == 0 {
		return false
	}
	return callsAny(info, call)
}

// counted reports whether e is a count, or one of counts, a variable set to
// one.
func counted(info *types.Info, e ast.Expr, counts map[types.Object]bool) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return isLoad(info, e) || isCount(info, e) || ok && counts[info.Uses[id]]
}

// exceeds reports whether cond holds only once something happened: a count
// that is not 0 or is over a bound, or a flag that is set.
func exceeds(info *types.Info, cond ast.Expr, counts map[types.Object]bool) bool {
	if counted(info, cond, counts) {
		return true
	}
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || !counted(info, bin.X, counts) {
		return false
	}
	return bin.Op == token.GTR || bin.Op == token.GEQ || bin.Op == token.NEQ && isZero(info, bin.Y)
}

// onlyWords say, in a failure, that the count was already right before the
// sleep: "want only the first attempt", "polled 2 times with nothing changed".
var onlyWords = regexp.MustCompile(`(?i)\b(?:only|still|again|unchanged|no (?:more|second|other|further)|nothing (?:changed|new))\b`)

// staysPut reports whether ifs fails the test when a count is not the number
// it had before the sleep, as its message says.
func staysPut(info *types.Info, ifs *ast.IfStmt, counts map[types.Object]bool) bool {
	bin, ok := ast.Unparen(ifs.Cond).(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ || !counted(info, bin.X, counts) {
		return false
	}
	found := false
	ast.Inspect(ifs.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		found = found || ok && lit.Kind == token.STRING && onlyWords.MatchString(lit.Value)
		return !found
	})
	return found
}

func isZero(info *types.Info, e ast.Expr) bool {
	v := info.Types[e].Value
	return v != nil && v.Kind() == constant.Int && constant.Sign(v) == 0
}

// arrivalFails reports whether sel fails the test when a channel delivers
// and goes on when none does.
func arrivalFails(sel *ast.SelectStmt) bool {
	arrival, idle := false, false
	for _, c := range sel.Body.List {
		cc := c.(*ast.CommClause)
		if cc.Comm == nil {
			idle = !callsFail(cc.Body)
		} else {
			arrival = arrival || callsFail(cc.Body)
		}
	}
	return arrival && idle
}

// fails reports whether body fails the test.
func fails(body *ast.BlockStmt) bool { return callsFail(body.List) }

func callsFail(list []ast.Stmt) bool {
	for _, s := range list {
		for _, name := range []string{"Fatal", "Fatalf", "Error", "Errorf", "Fail", "FailNow"} {
			if callsMethod(s, name) {
				return true
			}
		}
	}
	return false
}

// assertsNothing reports whether call is an assertion (second result), and
// whether it says that an atomic count is 0 or a flag is not set (first).
func assertsNothing(info *types.Info, call *ast.CallExpr, counts map[types.Object]bool) (nothing, check bool) {
	fn := callee(info, call)
	if fn == nil || fn.Pkg() == nil || !strings.Contains(fn.Pkg().Path(), "testify") {
		return false, false
	}
	reads := false
	zero := strings.HasPrefix(fn.Name(), "Zero") || strings.HasPrefix(fn.Name(), "False")
	for _, a := range call.Args {
		id, ok := ast.Unparen(a).(*ast.Ident)
		reads = reads || isLoad(info, a) || isCount(info, a) || ok && counts[info.Uses[id]]
		zero = zero || strings.HasPrefix(fn.Name(), "Equal") && isZero(info, a)
	}
	return reads && zero, true
}

// endsTest reports whether the sleep is the last statement of a test: it is
// followed by nothing that could check what happened meanwhile.
func endsTest(stack []ast.Node) bool {
	top := topFunc(stack)
	if top == nil || top.Recv != nil || !strings.HasPrefix(top.Name.Name, "Test") {
		return false
	}
	list, i := neighbours(stack)
	return i >= 0 && i == len(list)-1 && stack[len(stack)-3] == ast.Node(top.Body)
}

// measuresWindow reports whether the sleep is the window a measurement is
// taken over: the statement before it reads time.Now into a variable, and
// one shortly after takes time.Since of it, so what is checked scales with
// the time that really passed.
func measuresWindow(info *types.Info, stack []ast.Node) bool {
	list, i := neighbours(stack)
	if i < 1 {
		return false
	}
	as, ok := list[i-1].(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 || !calls(info, as.Rhs[0], "time", "Now") {
		return false
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	start := info.ObjectOf(id)
	for _, s := range list[i+1 : min(len(list), i+1+windowReach)] {
		if a, ok := s.(*ast.AssignStmt); ok && calls(info, a, "time", "Since") && uses(info, a, start) {
			return true
		}
	}
	return false
}

// uses reports whether n uses v.
func uses(info *types.Info, n ast.Node, v types.Object) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && v != nil && info.Uses[id] == v {
			found = true
		}
		return !found
	})
	return found
}

// onRequest reports whether the test fd does nothing unless an environment
// variable asks for it: an if at the top of its body returns or skips, and
// the body reads the environment. Such a test that ends in a sleep is a
// child process that another test starts and ends, or a probe held open for
// a tool outside it: the sleep holds it there.
func onRequest(info *types.Info, fd *ast.FuncDecl) bool {
	leaves := slices.ContainsFunc(fd.Body.List, func(s ast.Stmt) bool {
		x, ok := s.(*ast.IfStmt)
		if !ok || len(x.Body.List) == 0 {
			return false
		}
		_, returns := x.Body.List[len(x.Body.List)-1].(*ast.ReturnStmt)
		return returns || callsMethod(x.Body, "Skip") || callsMethod(x.Body, "Skipf") || callsMethod(x.Body, "SkipNow")
	})
	reads := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			fn := callee(info, call)
			reads = reads || fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "os" && (fn.Name() == "Getenv" || fn.Name() == "LookupEnv")
		}
		return !reads
	})
	return leaves && reads
}
