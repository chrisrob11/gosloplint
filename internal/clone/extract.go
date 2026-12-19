package clone

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// extend adds to both sides of c the statements after them that are alike
// but for each function's own names: a run is recorded at the size that
// reaches the minimum, so the return that ends two copied functions can
// lie past it.
func (d *Detector) extend(c *Clone, a, b *run) {
	if len(a.stmts) != len(b.stmts) {
		return
	}
	i := slices.Index(c.A.block, a.stmts[len(a.stmts)-1]) + 1
	j := slices.Index(c.B.block, b.stmts[len(b.stmts)-1]) + 1
	for ; i < len(c.A.block) && j < len(c.B.block); i, j = i+1, j+1 {
		na, nb := *a, *b
		na.stmts, nb.stmts = append(slices.Clone(a.stmts), c.A.block[i]), append(slices.Clone(b.stmts), c.B.block[j])
		wa, wb := c.A, c.B
		wa.End, wb.End = d.line(c.A.block[i].End()), d.line(c.B.block[j].End())
		if wa.overlaps(wb) || compare(na, nb).size() > compare(*a, *b).size() {
			return
		}
		*a, *b, c.A, c.B = na, nb, wa, wb
	}
}

// advice is what moving a clone's run into one function must not change:
// cut is the fix of a run whose defer would run too early, "" for a run
// that moves whole, and notes are what else each caller relies on.
type advice struct {
	cut   string
	notes []string
	// oneCall is the call that is all the copies differ in, nil when they
	// differ in anything else.
	oneCall *place
}

// run is one side of a clone read as code to move: stmts, consecutive
// statements of a block of the function whose type and body are ft and
// body.
type run struct {
	fset  *token.FileSet
	info  *types.Info
	pkg   string // the import path of its package
	funcs decls
	fd    *ast.FuncDecl
	ft    *ast.FuncType
	body  *ast.BlockStmt
	stmts []ast.Stmt
}

// newRun is the side s of a clone, its statements those of its block that
// its lines cover, the runs folded into it and what lies between them.
func (d *Detector) newRun(s Span) run {
	r := run{fset: d.fset, info: s.info, pkg: s.pkg, funcs: d.funcs, fd: s.fd, ft: s.fd.Type, body: s.fd.Body}
	for _, st := range s.block {
		if d.line(st.Pos()) >= s.Start && d.line(st.End()) <= s.End {
			r.stmts = append(r.stmts, st)
		}
	}
	ast.Inspect(s.fd.Body, func(n ast.Node) bool {
		if n == nil || n.Pos() > s.Pos || n.End() <= s.Pos {
			return false
		}
		if n, ok := n.(*ast.FuncLit); ok {
			r.ft, r.body = n.Type, n.Body
		}
		return true
	})
	return r
}

func (d *Detector) line(p token.Pos) int { return d.fset.Position(p).Line }

func (r run) line(p token.Pos) int { return r.fset.Position(p).Line }

// ends reports whether the function is over once r is: every path out of r
// returns, or nothing follows it. With quiet set, a return of names and
// literals, which no defer can change, counts as nothing.
func (r run) ends(quiet bool) bool {
	return len(r.stmts) == 0 || terminates(r.stmts[len(r.stmts)-1]) || tail(r.body.List, r.stmts[len(r.stmts)-1], quiet)
}

// tail reports whether nothing follows last, a statement at some depth of
// list, before the function that list ends returns.
func tail(list []ast.Stmt, last ast.Stmt, quiet bool) bool {
	i := slices.IndexFunc(list, func(s ast.Stmt) bool { return s.Pos() <= last.Pos() && last.End() <= s.End() })
	if i < 0 {
		return false
	}
	if rest := list[i+1:]; len(rest) > 0 && (!quiet || !quietReturn(rest[0])) {
		return false
	}
	if list[i] == last {
		return true
	}
	switch s := list[i].(type) {
	case *ast.BlockStmt:
		return tail(s.List, last, quiet)
	case *ast.LabeledStmt:
		return tail([]ast.Stmt{s.Stmt}, last, quiet)
	case *ast.IfStmt:
		if s.Else != nil && s.Else.Pos() <= last.Pos() {
			return tail([]ast.Stmt{s.Else}, last, quiet)
		}
		return tail(s.Body.List, last, quiet)
	case *ast.SwitchStmt:
		return tailClause(s.Body, last, quiet)
	case *ast.TypeSwitchStmt:
		return tailClause(s.Body, last, quiet)
	case *ast.SelectStmt:
		return tailClause(s.Body, last, quiet)
	}
	return false
}

// tailClause is tail in the clause of body, a switch's or a select's, that
// holds last.
func tailClause(body *ast.BlockStmt, last ast.Stmt, quiet bool) bool {
	return slices.ContainsFunc(body.List, func(c ast.Stmt) bool {
		return last.Pos() >= c.Pos() && last.End() <= c.End() && tail(clauseBody(c), last, quiet)
	})
}

// clauseBody is the statements of s, a switch's or a select's clause.
func clauseBody(s ast.Stmt) []ast.Stmt {
	switch c := s.(type) {
	case *ast.CaseClause:
		return c.Body
	case *ast.CommClause:
		return c.Body
	}
	return nil
}

// quietReturn reports whether s returns names and literals alone.
func quietReturn(s ast.Stmt) bool {
	ret, ok := s.(*ast.ReturnStmt)
	return ok && !slices.ContainsFunc(ret.Results, func(e ast.Expr) bool {
		_, lit := e.(*ast.BasicLit)
		return !lit && identName(e) == ""
	})
}

// terminates reports whether no path leaves s but by a return or a panic.
func terminates(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		return len(s.List) > 0 && terminates(s.List[len(s.List)-1])
	case *ast.IfStmt:
		return s.Else != nil && terminates(s.Body) && terminates(s.Else)
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		return ok && isIdent(call.Fun, "panic")
	}
	return false
}

// own calls visit with each node of stmts that runs in their own function,
// not in a function literal.
func own(stmts []ast.Stmt, visit func(ast.Node)) {
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			if n != nil {
				visit(n)
			}
			_, lit := n.(*ast.FuncLit)
			return !lit
		})
	}
}

// early is the index in r.stmts of each statement holding a defer that a
// path leaves r by without returning, and the first such defer: in a
// function of its own it runs before what follows r, not after.
func (r run) early() (at []int, first *ast.DeferStmt) {
	for i, s := range r.stmts {
		if d := earlyDefer(s); d != nil {
			at = append(at, i)
			if first == nil {
				first = d
			}
		}
	}
	return at, first
}

// earlyDefer is the first defer in s outside a block that ends by returning.
func earlyDefer(s ast.Stmt) *ast.DeferStmt {
	var found *ast.DeferStmt
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt:
			if terminates(n) {
				return false
			}
		case *ast.CaseClause, *ast.CommClause:
			if body := clauseBody(n.(ast.Stmt)); len(body) > 0 && terminates(body[len(body)-1]) {
				return false
			}
		case *ast.DeferStmt:
			if found == nil {
				found = n
			}
			return false
		}
		return found == nil
	})
	return found
}

// advise sets what sharing c's statements must keep: where its defers go,
// and what each caller needs back. It narrows c to the part one function
// can take, and reports false when there is none (see worth).
func (d *Detector) advise(c *Clone) bool {
	a, b := d.newRun(c.A), d.newRun(c.B)
	if len(a.stmts) == 0 || len(b.stmts) == 0 {
		return true
	}
	d.extend(c, &a, &b)
	if !shares(a, b) && !d.narrow(c, &a, &b) {
		return false
	}
	for i := range c.more {
		m := &c.more[i]
		if ma, mb := d.newRun(m.A), d.newRun(m.B); len(ma.stmts) > 0 && len(mb.stmts) > 0 {
			d.extend(m, &ma, &mb)
		}
	}
	rest := false
	if at, first := b.early(); first != nil && (!a.ends(true) || !b.ends(true)) {
		if c.advice.cut, rest = d.cut(c, &a, &b, at, first); c.advice.cut == "" {
			return false
		}
	}
	if n := bareRecover(b.stmts); n != nil {
		c.advice.notes = append(c.advice.notes, fmt.Sprintf("call recover (line %d) in each deferred function and pass "+
			"its result in, as it returns nil in a function that one calls", b.line(n.Pos())))
	}
	p := planFor(a, b)
	if rest && len(p.shared)+len(p.pointers) > 0 {
		// A deferred cleanup of what the rest of the caller adds to: the
		// func's copy would hide it from the cleanup.
		return false
	}
	if !rest && !p.worth(true) {
		return false // the part a defer leaves
	}
	c.advice.notes = append(c.advice.notes, p.notes(rest)...)
	if len(p.places) == 1 && p.places[0].kind == call && p.places[0].note == "" {
		c.advice.oneCall = &p.places[0]
	} else if note := p.drift(); note != "" {
		c.advice.notes = append(c.advice.notes, note)
	}
	return true
}

// shares reports whether one function can take a and b (see plan.worth).
// Where a defer will cut them, what they need back is judged of the part.
func shares(a, b run) bool {
	p := planFor(a, b)
	if _, first := b.early(); first != nil && (!a.ends(true) || !b.ends(true)) {
		return p.worth(false)
	}
	return p.worth(true)
}

// cut is the fix of a run whose defer, first, has statements after it that
// count on it: share the larger part of the run on one side of its defers,
// narrowing a and b to it. When that part is under two thirds of the
// minimum size, a run of twice the minimum or more is a function that takes
// the rest of each caller as a func, rest; of a smaller one too little is
// left to share, and the fix is "". A test's helper can take the defer with
// it, as t.Cleanup runs at the test's end.
func (d *Detector) cut(c *Clone, a, b *run, at []int, first *ast.DeferStmt) (fix string, rest bool) {
	text := "`defer " + brief(source(d.fset, first.Call)) + "`"
	if _, ok := first.Call.Fun.(*ast.FuncLit); ok {
		text = "the defer"
	}
	text += fmt.Sprintf(" (line %d)", b.line(first.Pos()))
	lo, hi, most, all := 0, 0, 0, 0
	for _, s := range b.stmts {
		_, size := shape(s)
		all += size
	}
	from := 0
	for _, end := range append(slices.Clone(at), len(b.stmts)) {
		n := 0
		for _, s := range b.stmts[from:end] {
			_, size := shape(s)
			n += size
		}
		if n > most {
			lo, hi, most = from, end, n
		}
		from = end + 1
	}
	if 3*most < 2*d.cfg.minNodes() {
		if c.Check(false) == Test {
			return "move the shared steps into a helper that calls t.Helper() and registers " + text +
				" with t.Cleanup instead: a defer runs when the helper returns, before the rest of the test", false
		}
		if all < 2*d.cfg.minNodes() {
			return "", false
		}
		return "move the shared statements into one function that takes what follows them in each copy as a func, calls it last and " +
			"returns its error: " + text + " runs when its function returns, so a function of these lines alone would run it before " +
			"the statements that need it", true
	}
	a.stmts, b.stmts = a.stmts[lo:hi], b.stmts[lo:hi]
	return fmt.Sprintf("move lines %d-%d into one function both call, and leave %s in each copy: in a shared function "+
		"it would run on return, before the statements that need it",
		b.line(b.stmts[0].Pos()), b.line(b.stmts[len(b.stmts)-1].End()), text), false
}

// bareRecover is a call of recover in stmts themselves: it works only in
// the function deferred.
func bareRecover(stmts []ast.Stmt) ast.Node {
	var found ast.Node
	own(stmts, func(n ast.Node) {
		if call, ok := n.(*ast.CallExpr); ok && found == nil && isIdent(call.Fun, "recover") {
			found = call
		}
	})
	return found
}

// returned is what the returns of r that must end its caller too are: their
// lines, and how many results the caller needs back for them: none of one
// it can write itself, the same literal at each. A return of an error that
// is not nil there is not one, as a caller checks the error it gets back;
// given is set when one of the others gives such a result.
func (r run) returned() (lines []string, values int, given bool) {
	var first *ast.ReturnStmt
	back := map[int]bool{}
	own(r.stmts, func(n ast.Node) {
		x, ok := n.(*ast.ReturnStmt)
		if !ok {
			return
		}
		if r.fails(x) {
			back[len(x.Results)-1] = true
			return
		}
		if first == nil {
			first = x
		}
		lines = append(lines, strconv.Itoa(r.line(x.Pos())))
		for i, e := range x.Results {
			if !isConstant(e) || len(first.Results) <= i || source(r.fset, first.Results[i]) != source(r.fset, e) {
				back[i], given = true, true
			}
		}
	})
	return lines, len(back), given
}

// isConstant reports whether e is a literal, nil, true or false.
func isConstant(e ast.Expr) bool {
	_, lit := e.(*ast.BasicLit)
	zero, ok := e.(*ast.CompositeLit)
	return lit || ok && len(zero.Elts) == 0 || isIdent(e, "nil") || isIdent(e, "true") || isIdent(e, "false")
}

// fails reports whether ret returns an error its function declares, one
// the code shows is not nil there: made on the spot, a sentinel, or tested
// by the if around it. `return d.replyError(msg)` is nil once the reply is
// sent, and `return err` after a write nil when it worked: the caller a
// shared function returns that to goes on where the copy stopped.
func (r run) fails(ret *ast.ReturnStmt) bool {
	res := r.ft.Results
	if res == nil || len(res.List) == 0 || len(ret.Results) == 0 || !isIdent(res.List[len(res.List)-1].Type, "error") {
		return false
	}
	switch e := ast.Unparen(ret.Results[len(ret.Results)-1]).(type) {
	case *ast.CallExpr:
		name := source(r.fset, e.Fun)
		return name == "fmt.Errorf" || name == "errors.New"
	case *ast.UnaryExpr:
		_, lit := e.X.(*ast.CompositeLit)
		return e.Op == token.AND && lit
	case *ast.CompositeLit:
		return true
	case *ast.SelectorExpr:
		return sentinelName(e.Sel.Name)
	case *ast.Ident:
		return sentinelName(e.Name) && !locals(r.fd)[e.Name] || r.notNil(e.Name, ret)
	}
	return false
}

// sentinelName reports whether name is spelled as an error variable of a
// package: ErrNotFound, errClosed.
func sentinelName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Err")
	if !ok {
		rest, ok = strings.CutPrefix(name, "err")
	}
	return ok && rest != "" && rest[0] >= 'A' && rest[0] <= 'Z'
}

// notNil reports whether the innermost if around ret whose condition names
// the error name returns only when it is not nil, with no assignment to it
// in between.
func (r run) notNil(name string, ret *ast.ReturnStmt) bool {
	ok := false
	ast.Inspect(r.body, func(n ast.Node) bool {
		if n == nil || n.Pos() > ret.Pos() || n.End() < ret.End() {
			return false
		}
		if is, isIf := n.(*ast.IfStmt); isIf && is.Body.Pos() <= ret.Pos() && ret.End() <= is.Body.End() && testsNotNil(is.Cond, name) {
			ok = !assigns(is.Body, name, ret.Pos())
		}
		return true
	})
	return ok
}

// testsNotNil reports whether cond holds only when name is not nil.
func testsNotNil(cond ast.Expr, name string) bool {
	switch e := ast.Unparen(cond).(type) {
	case *ast.BinaryExpr:
		if e.Op == token.LAND {
			return testsNotNil(e.X, name) || testsNotNil(e.Y, name)
		}
		return e.Op == token.NEQ && isIdent(e.X, name) && isIdent(e.Y, "nil")
	case *ast.CallExpr:
		// errors.Is(err, ErrX) and errors.As(err, &x) are false for nil.
		sel, ok := e.Fun.(*ast.SelectorExpr)
		return ok && isIdent(sel.X, "errors") && (sel.Sel.Name == "Is" || sel.Sel.Name == "As") && len(e.Args) == 2 && isIdent(e.Args[0], name)
	}
	return false
}

// assigns reports whether a statement under n before end assigns name.
func assigns(n ast.Node, name string, end token.Pos) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if as, ok := x.(*ast.AssignStmt); ok && as.Pos() < end {
			found = found || slices.ContainsFunc(as.Lhs, func(e ast.Expr) bool { return isIdent(e, name) })
		}
		return !found
	})
	return found
}

// jumps are the break, continue, goto and fallthrough statements of r to a
// statement outside r.
func (r run) jumps() []*ast.BranchStmt {
	labels := map[string]bool{}
	own(r.stmts, func(n ast.Node) {
		if l, ok := n.(*ast.LabeledStmt); ok {
			labels[l.Label.Name] = true
		}
	})
	var out []*ast.BranchStmt
	var walk func(n ast.Node, loop, breaks bool)
	walk = func(n ast.Node, loop, breaks bool) {
		ast.Inspect(n, func(x ast.Node) bool {
			if x == n {
				return true
			}
			switch x := x.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt, *ast.RangeStmt:
				walk(x, true, true)
				return false
			case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				walk(x, loop, true)
				return false
			case *ast.BranchStmt:
				switch {
				case x.Label != nil && !labels[x.Label.Name],
					x.Label == nil && (x.Tok == token.CONTINUE && !loop || x.Tok == token.BREAK && !breaks),
					x.Tok == token.FALLTHROUGH && slices.Contains(r.stmts, ast.Stmt(x)):
					out = append(out, x)
				}
			}
			return true
		})
	}
	walk(&ast.BlockStmt{List: r.stmts}, false, false)
	return out
}

// declares are the names s, a statement of a block, declares in the block.
func declares(s ast.Stmt) []*ast.Ident {
	var out []*ast.Ident
	switch s := s.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			for _, e := range s.Lhs {
				if id, ok := e.(*ast.Ident); ok {
					out = append(out, id)
				}
			}
		}
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			for _, sp := range gd.Specs {
				out = append(out, sp.(*ast.ValueSpec).Names...)
			}
		}
	}
	return out
}

// brief is s on one line, cut to what a message can hold.
func brief(s string) string {
	const most = 48
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		return string(r[:most-3]) + "..."
	}
	return s
}
