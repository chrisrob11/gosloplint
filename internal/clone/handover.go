package clone

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// nodesPerValue is how many syntax nodes a run must have for each value
	// one function of it is handed or hands back: a run of the default
	// minimum size may have three. With more, the parameter list and the
	// calls are as long as what they replace, and harder to read.
	nodesPerValue = 20
	// manyValues is when a signature is hard to read on its own, so the
	// run must save nodesPerManyValue nodes for each.
	manyValues        = 5
	nodesPerManyValue = 60
	// genericLines is the most lines of a run left alone when its function
	// needs a type parameter: the copies read better.
	genericLines = 15
	// nodesPerField is how many nodes a run must have for each field of a
	// struct its function takes.
	nodesPerField = 20
)

// plan is what one function of two runs is handed and hands back.
type plan struct {
	*comparison
	handover
	// returns are the lines of b that return early, ending each caller, and
	// values how many results those, and the errors b returns, need back;
	// jumps are the statements that leave a loop around b.
	returns []string
	values  int
	given   bool // an early return has results only the run knows
	jumps   []*ast.BranchStmt
	// jumpLines are the lines of jumps.
	jumpLines []string
	// stops are the lines of b's returns of an error where b also hands back
	// the error variable errVar, which each caller goes on to read: two
	// errors, of which the first alone ends the caller.
	stops  []string
	errVar string
	nodes  int
	lines  int
}

// planFor reads runs a and b, of as many statements, as one function.
func planFor(a, b run) *plan {
	p := &plan{comparison: compare(a, b)}
	if p.unmatched() {
		return p
	}
	follows := !a.ends(false) || !b.ends(false)
	p.handover = b.handover(follows)
	p.add(a.handover(follows), p.vars)
	for _, j := range b.jumps() {
		p.jumps, p.jumpLines = append(p.jumps, j), append(p.jumpLines, strconv.Itoa(b.line(j.Pos())))
	}
	p.lines = b.line(b.stmts[len(b.stmts)-1].End()) - b.line(b.stmts[0].Pos()) + 1
	for _, s := range b.stmts {
		_, n := shape(s)
		p.nodes += n
	}
	if follows {
		p.returns, p.values, p.given = b.returned()
		p.twoErrors(a, b)
	}
	// The function writes those zeros itself unless each caller can.
	p.whole = p.whole || p.zeros && (p.given || !follows)
	return p
}

// twoErrors sets p's stops and errVar. A caller that returns the error as it
// is right after the run treats the two alike.
func (p *plan) twoErrors(a, b run) {
	for _, v := range append(slices.Clone(p.results), p.carried...) {
		if !isError(v) || b.passesOn(v.Name()) && slices.ContainsFunc(slices.Collect(maps.Keys(p.vars)), func(w *types.Var) bool {
			return p.vars[w] == v && a.passesOn(w.Name())
		}) {
			continue
		}
		own(b.stmts, func(n ast.Node) {
			if ret, ok := n.(*ast.ReturnStmt); ok && b.fails(ret) {
				p.stops, p.errVar = append(p.stops, strconv.Itoa(b.line(ret.Pos()))), v.Name()
			}
		})
		return
	}
}

// passesOn reports whether the statement after r returns the error named
// name, as it is, when it is not nil.
func (r run) passesOn(name string) bool {
	next := r.next()
	is, ok := next.(*ast.IfStmt)
	if !ok || is.Init != nil || len(is.Body.List) != 1 {
		return false
	}
	cond, isCmp := is.Cond.(*ast.BinaryExpr)
	ret, isRet := is.Body.List[0].(*ast.ReturnStmt)
	return isCmp && cond.Op == token.NEQ && isIdent(cond.X, name) && isIdent(cond.Y, "nil") &&
		isRet && len(ret.Results) > 0 && isIdent(ret.Results[len(ret.Results)-1], name)
}

// next is the statement after r in its block, or nil.
func (r run) next() ast.Stmt {
	var found ast.Stmt
	last := r.stmts[len(r.stmts)-1]
	eachStmtList(r.body, func(list []ast.Stmt) {
		if i := slices.Index(list, last); i >= 0 && i+1 < len(list) {
			found = list[i+1]
		}
	})
	return found
}

// add joins to h what the earlier copy's callers need back, vars mapping
// its variables to the later one's.
func (h *handover) add(a handover, vars map[*types.Var]*types.Var) {
	has := func(v *types.Var) bool {
		return slices.Contains(h.results, v) || slices.Contains(h.carried, v) || slices.Contains(h.pinned, v) || slices.Contains(h.shared, v) || slices.Contains(h.pointers, v)
	}
	join := func(to *[]*types.Var, from []*types.Var) {
		for _, v := range from {
			if w := vars[v]; w != nil && !has(w) {
				*to = append(*to, w)
			}
		}
	}
	// What one copy sets in place, or shares with a literal, goes by pointer.
	for _, v := range append(slices.Clone(a.pointers), a.carried...) {
		h.results = slices.DeleteFunc(h.results, func(w *types.Var) bool { return w == vars[v] })
	}
	for _, v := range a.pointers {
		h.carried = slices.DeleteFunc(h.carried, func(w *types.Var) bool { return w == vars[v] })
	}
	join(&h.pointers, a.pointers)
	join(&h.pinned, a.pinned)
	join(&h.shared, a.shared)
	join(&h.carried, a.carried)
	join(&h.results, a.results)
	for _, v := range a.declared {
		if w := vars[v]; w != nil && !has(w) && !slices.Contains(h.declared, w) {
			h.declared = append(h.declared, w)
		}
	}
	h.declared = slices.DeleteFunc(h.declared, has)
	slices.SortStableFunc(h.results, errorLast)
	slices.SortStableFunc(h.carried, errorLast)
}

// errorLast orders a variable of type error after the others.
func errorLast(a, b *types.Var) int {
	rank := func(v *types.Var) int {
		if isError(v) {
			return 1
		}
		return 0
	}
	return rank(a) - rank(b)
}

func isError(v *types.Var) bool {
	return types.Identical(v.Type(), types.Universe.Lookup("error").Type())
}

// handed counts the values p's function takes to tell the copies apart and
// the variables it hands back, and all adds what its early exits need back: a
// result, a bool, an error. A func parameter that stands for a value counts
// twice: one to write at each call, and to call for the value.
func (p *plan) handed() (handed, all int) {
	n := len(p.results) + len(p.carried) + len(p.pinned) + len(p.shared)
	if !p.embeds() {
		n += len(p.sets)
	}
	for _, pl := range p.places {
		switch {
		case pl.kind == accessor:
			n += 2
		case pl.kind != typ || p.whole:
			n++
		}
	}
	if p.nilTest != "" {
		n++
	}
	n += len(p.common)
	switch reads := len(p.reads); {
	case p.embeds():
		n++
	case p.viaFunc():
		n += 2 * reads
	case p.asStruct():
		n += 2
	default:
		n += reads
	}
	all = n + p.values
	if len(p.returns) > 0 || len(p.jumps) > 0 {
		all++
	}
	return n, all
}

// embeds reports whether the fields p's function reads and sets of the two
// types are better one struct both embed, with the function its method: it
// sets one, and all are the types' own.
func (p *plan) embeds() bool { return len(p.sets) > 0 && !p.deep && !p.viaFunc() }

// asStruct reports whether p's function takes the fields it reads of a value
// of two types as one struct each caller fills: three or more of them, and
// a run long enough to be worth that.
func (p *plan) asStruct() bool {
	reads := len(p.reads)
	return !p.viaFunc() && reads >= 3 && p.nodes >= reads*nodesPerField
}

// viaFunc reports whether p's function needs a func for each field it reads
// of a value of two types, having the value itself and no way to the field.
func (p *plan) viaFunc() bool { return p.whole || len(p.inner) > 0 }

// worth reports whether p's function reads better than the two copies. It
// does not when a statement of one has no match in the other, when they
// call two functions or more that differ, when they leave for two places,
// when it would be generic and is short, or needs two funcs or more to read
// fields, or when it is handed, and hands back, too many values for its
// size. What early exits hand back is not counted where exits is false: a
// defer will cut the run before them.
func (p *plan) worth(exits bool) bool {
	if p.unmatched() || !p.oneWayOut() || p.generic() && p.lines <= genericLines || p.viaFunc() && len(p.reads) > 1 {
		return false
	}
	calls := 0
	for _, pl := range p.places {
		if pl.kind == call {
			calls++
		}
	}
	handed, all := p.handed()
	return calls <= 1 && p.nodes >= handed*nodesPerValue && (!exits || all < manyValues || p.nodes >= all*nodesPerManyValue)
}

// oneWayOut reports whether every early exit of p's run goes to one place.
func (p *plan) oneWayOut() bool {
	for _, j := range p.jumps {
		if j.Tok != token.BREAK && j.Tok != token.CONTINUE || j.Tok != p.jumps[0].Tok || labelOf(j) != labelOf(p.jumps[0]) {
			return false
		}
	}
	return len(p.jumps) == 0 || len(p.returns) == 0
}

func labelOf(j *ast.BranchStmt) string {
	if j.Label == nil {
		return ""
	}
	return j.Label.Name
}

// narrow cuts c, and its runs a and b, to the largest part of them that one
// function can take (see worth) and that is still of the minimum size, and
// reports whether there is one. Its further copies go: they copy lines that
// may be cut.
func (d *Detector) narrow(c *Clone, a, b *run) bool {
	type part struct{ i, j, n, nodes int }
	sa, sb := shapes(a.stmts), shapes(b.stmts)
	var parts []part
	for i := range sa {
		for j := range sb {
			nodes := 0
			for n := 1; i+n <= len(sa) && j+n <= len(sb) && sa[i+n-1] == sb[j+n-1]; n++ {
				nodes += sb[j+n-1].nodes
				if nodes >= d.cfg.minNodes() && n >= d.cfg.minStatements() {
					parts = append(parts, part{i, j, n, nodes})
				}
			}
		}
	}
	slices.SortStableFunc(parts, func(p, q part) int { return cmp.Compare(q.nodes, p.nodes) })
	for _, p := range parts {
		na, nb := *a, *b
		na.stmts, nb.stmts = a.stmts[p.i:p.i+p.n], b.stmts[p.j:p.j+p.n]
		sideA, sideB := d.side(c.A, na), d.side(c.B, nb)
		if sideA.overlaps(sideB) || !shares(na, nb) {
			continue
		}
		*a, *b, c.A, c.B, c.more = na, nb, sideA, sideB, nil
		return true
	}
	return false
}

// stmtShape is what shape says of a statement.
type stmtShape struct {
	hash  uint64
	nodes int
}

func shapes(stmts []ast.Stmt) []stmtShape {
	out := make([]stmtShape, len(stmts))
	for i, s := range stmts {
		out[i].hash, out[i].nodes = shape(s)
	}
	return out
}

// side is s cut to r's statements.
func (d *Detector) side(s Span, r run) Span {
	s.Pos, s.at, s.stmts = r.stmts[0].Pos(), slices.Index(s.block, r.stmts[0]), r.stmts
	s.Start, s.End = d.line(r.stmts[0].Pos()), d.line(r.stmts[len(r.stmts)-1].End())
	return s
}

var (
	copied = regexp.MustCompile(`(?i)\b(duplicat\w*|cop(y|ies|ied)|mirror\w*|twin|re-?implement\w*)\b`)
	// onPurpose matches why a doc comment keeps a copy.
	onPurpose = regexp.MustCompile(`(?i)\b(deliberate\w*|intentional\w*|on purpose|by design|rather than (shar|import)\w*|instead of (shar|import)\w*|` +
		`(import|dependency) cycle|(can ?not|can't|must not|may not|avoids?|without) (import|depend)\w*|in (sync|step|lockstep)|stays? independent)\b`)
	inlining = regexp.MustCompile(`(?i)\bcompiler\b.*\binlin(e|ed|es|ing)\b|\binlin(able|ed|ing)\b.*\b(compiler|budget)\b|\b(stays?|kept?|keeps?|remains?) inlin(able|ed)\b`)
)

// deliberate reports whether the doc comment of either copy's function says
// in one sentence that it is a copy and why it stays one: "a package-local
// duplicate of validation's canonicalActor, rather than sharing an import";
// or that the compiler must inline it, which a call in it may stop.
func (c Clone) deliberate() bool {
	return slices.ContainsFunc([]*ast.FuncDecl{c.A.fd, c.B.fd}, func(fd *ast.FuncDecl) bool {
		if fd == nil || fd.Doc == nil {
			return false
		}
		doc := strings.Join(strings.Fields(fd.Doc.Text()), " ")
		return slices.ContainsFunc(strings.Split(doc, ". "), func(s string) bool {
			return copied.MatchString(s) && onPurpose.MatchString(s) || inlining.MatchString(s)
		})
	})
}
