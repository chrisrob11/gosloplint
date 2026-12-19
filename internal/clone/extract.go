package clone

import (
	"fmt"
	"go/ast"
	"go/token"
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
		if wa.overlaps(wb) || len(differences(na, nb)) > len(differences(*a, *b)) {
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
	fd    *ast.FuncDecl
	ft    *ast.FuncType
	body  *ast.BlockStmt
	stmts []ast.Stmt
}

// newRun is the side s of a clone, its statements those of its block that
// its lines cover, the runs folded into it and what lies between them.
func (d *Detector) newRun(s Span) run {
	r := run{fset: d.fset, fd: s.fd, ft: s.fd.Type, body: s.fd.Body}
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
	if !d.worth(a, b) && !d.narrow(c, &a, &b) {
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
	follows := !a.ends(false) || !b.ends(false)
	if follows {
		c.advice.notes = append(c.advice.notes, b.exits()...)
	}
	if names := b.results(follows); len(names) > 0 && rest {
		if slices.ContainsFunc(names, func(n string) bool { return b.sharedWithLiteral(n, true) }) {
			// A deferred cleanup of what the rest of the caller adds to: the
			// func's copy would hide it from the cleanup.
			return false
		}
		c.advice.notes = append(c.advice.notes, "pass "+list(names)+" to that func, which reads what these lines set")
	} else if len(names) > 0 {
		c.advice.notes = append(c.advice.notes, d.giveBack(b, names))
	}
	if note := d.takes(b); note != "" {
		c.advice.notes = append(c.advice.notes, note)
	}
	places := differences(a, b)
	if len(places) == 1 && places[0].kind == call {
		c.advice.oneCall = &places[0]
	} else if note := drift(places); note != "" {
		c.advice.notes = append(c.advice.notes, note)
	}
	return true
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
		"it would run when that function returns, before the statements that need it",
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

// exits are the notes for the ways r leaves its function or a loop around
// r early, which a function r moves to cannot do for its caller. A return
// of an error that is not nil there is not one: a caller checks the error it
// gets back.
func (r run) exits() []string {
	var out []string
	var lines []string
	values := false
	own(r.stmts, func(n ast.Node) {
		if x, ok := n.(*ast.ReturnStmt); ok && !r.fails(x) {
			lines = append(lines, strconv.Itoa(r.line(x.Pos())))
			values = values || len(x.Results) > 0
		}
	})
	if len(lines) > 0 {
		at, back := "return at line "+lines[0], "a bool each caller checks"
		if len(lines) > 1 {
			at = "returns at lines " + list(lines)
		}
		if values {
			back = "what is returned there and " + back
		}
		out = append(out, "the "+at+" must still end each caller, so also return "+back)
	}
	if b := r.jump(); b != nil {
		out = append(out, fmt.Sprintf("the %s at line %d must stay in each caller, so return a bool that says when to",
			b.Tok, r.line(b.Pos())))
	}
	return out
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

// jump is a break, continue or goto of r to a statement outside r.
func (r run) jump() *ast.BranchStmt {
	labels := map[string]bool{}
	own(r.stmts, func(n ast.Node) {
		if l, ok := n.(*ast.LabeledStmt); ok {
			labels[l.Label.Name] = true
		}
	})
	var found *ast.BranchStmt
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
				out := x.Label != nil && !labels[x.Label.Name] ||
					x.Label == nil && (x.Tok == token.CONTINUE && !loop || x.Tok == token.BREAK && !breaks)
				if out && found == nil {
					found = x
				}
			}
			return true
		})
	}
	walk(&ast.BlockStmt{List: r.stmts}, false, false)
	return found
}

// results are the variables r sets that its function reads after r, when
// follows is set, and those of the functions around it.
func (r run) results(follows bool) []string {
	set, here := map[string]bool{}, map[string]bool{}
	for _, s := range r.stmts {
		for _, name := range declares(s) {
			set[name], here[name] = true, true
		}
	}
	own(r.stmts, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				for _, e := range n.Lhs {
					set[identName(e)] = true
				}
			}
		case *ast.IncDecStmt:
			set[identName(n.X)] = true
		}
	})
	inner := declared(r.stmts)
	read := map[string]bool{}
	if follows {
		read = r.readAfter()
	}
	if r.body != r.fd.Body {
		mine := locals(&ast.FuncDecl{Type: r.ft, Body: r.body})
		for name := range locals(r.fd) {
			// Set in a function literal, but a variable of the function
			// around it.
			read[name] = read[name] || !mine[name]
		}
	}
	var out []string
	for name := range set {
		if name != "" && name != "_" && (here[name] || !inner[name]) && read[name] {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// declares are the names s, a statement of a block, declares in the block.
func declares(s ast.Stmt) []string {
	var out []string
	switch s := s.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			for _, e := range s.Lhs {
				out = append(out, identName(e))
			}
		}
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			for _, sp := range gd.Specs {
				for _, n := range sp.(*ast.ValueSpec).Names {
					out = append(out, n.Name)
				}
			}
		}
	}
	return out
}

// readAfter are the names r's function reads after r before writing them.
func (r run) readAfter() map[string]bool {
	end := r.stmts[len(r.stmts)-1].End()
	written, read := map[string]bool{}, map[string]bool{}
	skip := map[*ast.Ident]bool{}
	ast.Inspect(r.body, func(n ast.Node) bool {
		if n == nil || n.End() <= end {
			return false
		}
		switch n := n.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
		case *ast.KeyValueExpr:
			if id, ok := n.Key.(*ast.Ident); ok {
				skip[id] = true
			}
		case *ast.AssignStmt:
			if n.Pos() < end || n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
				break
			}
			for _, e := range n.Rhs {
				ast.Inspect(e, func(x ast.Node) bool {
					if s, ok := x.(*ast.SelectorExpr); ok {
						skip[s.Sel] = true
					}
					if id, ok := x.(*ast.Ident); ok && !skip[id] && !written[id.Name] {
						read[id.Name] = true
					}
					return true
				})
			}
			for _, e := range n.Lhs {
				if id, ok := e.(*ast.Ident); ok {
					skip[id], written[id.Name] = true, written[id.Name] || !read[id.Name]
				}
			}
		case *ast.ReturnStmt:
			if n.Pos() >= end && len(n.Results) == 0 && r.ft.Results != nil {
				for _, f := range r.ft.Results.List {
					for _, id := range f.Names {
						read[id.Name] = read[id.Name] || !written[id.Name]
					}
				}
			}
		case *ast.Ident:
			if n.Pos() >= end && !skip[n] && !written[n.Name] {
				read[n.Name] = true
			}
		}
		return true
	})
	return read
}

// maxNamed is how many names or differences a message spells out.
const maxNamed = 3

// list joins names, the first maxNamed of them.
func list(names []string) string {
	switch n := len(names); {
	case n == 1:
		return names[0]
	case n > maxNamed:
		return strings.Join(names[:maxNamed], ", ") + fmt.Sprintf(" and %d more", n-maxNamed)
	default:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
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
