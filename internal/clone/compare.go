package clone

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// The kinds of a place where two copies differ, by what a shared function
// takes to tell them apart.
const (
	value    = iota // a value: one parameter
	field           // a field the run sets: a pointer parameter
	accessor        // a value only the run can read: a func parameter
	call            // a function called, with its arguments: a func parameter
	locked          // a value that must not be copied: a pointer parameter
	typ             // a type: a type parameter
	other           // the statements do not match: nothing can be passed
)

// place is a line of the later copy where the two differ: here and there
// are the two spellings, and note what they leave out.
type place struct {
	line        int
	kind        int
	here, there string
	note        string
	generic     bool   // a call whose copies return different types
	lit         string // the type of two composite literals
}

func (p place) said() string {
	here, there := brief(p.here), brief(p.there)
	switch {
	case p.here == p.there && here == "struct":
		return "each copy has its own struct type " + p.note
	case p.here == p.there:
		return strings.TrimSpace("each copy has its own `" + here + "` " + p.note)
	case strings.Join(strings.Fields(p.here), "") == strings.Join(strings.Fields(p.there), ""):
		return "`" + here + "`, spaced two ways"
	case here == there && p.lit != "" && p.kind == accessor:
		return "each copy builds its own `" + brief(p.lit) + "{...}` from what these lines set"
	case here == there && p.lit != "":
		return "each copy builds its own `" + brief(p.lit) + "{...}`, to pass whole"
	case here == there:
		// The two differ past what brief keeps.
		x, y := strings.Join(strings.Fields(p.here), " "), strings.Join(strings.Fields(p.there), " ")
		i := 0
		for i < len(x) && i < len(y) && x[i] == y[i] {
			i++
		}
		i = max(0, strings.LastIndexByte(x[:i], ' '))
		here, there = "..."+brief(x[i:]), "..."+brief(y[i:])
	}
	return strings.TrimSpace("`" + here + "` here, `" + there + "` there " + p.note)
}

// comparison is how two runs of as many statements differ.
type comparison struct {
	places []place
	// reads are the fields read of a value whose type differs between the
	// copies, as written in the later one, and sets those assigned. inner
	// are the reads of a value the run itself makes, which no caller has.
	reads, sets, inner []string
	// locks are those of reads and common that hold a lock or a buffer.
	locks []string
	// common are the structs both values embed, or one embeds and the other
	// is, that hold the other fields the copies use.
	common []string
	// deep is set when one of those is no field of a variable whose type
	// its own package declares, or not all are of one: the two types cannot
	// embed one struct.
	deep bool
	// whole is set when a value of two types is used other than by its
	// fields and methods: only a type parameter or an interface holds it.
	whole bool
	// zeros is set when the copies return zero values of two types.
	zeros bool
	// nilTest is the first value of two types compared with nil, and
	// nilPointer whether it is a pointer.
	nilTest    string
	nilPointer bool
	// words counts the strings that differ by a word an earlier place holds:
	// one parameter spells them all.
	words int
	// with are the functions each package declares alike, which move too.
	with []string
	// vars maps each variable of the earlier copy to the later one's.
	vars map[*types.Var]*types.Var
}

// generic reports whether a function of both copies needs a type parameter.
func (c *comparison) generic() bool {
	return slices.ContainsFunc(c.places, func(p place) bool { return p.generic || p.kind == typ && c.whole })
}

func (c *comparison) unmatched() bool {
	return slices.ContainsFunc(c.places, func(p place) bool { return p.kind == other })
}

// comparer reads two runs side by side.
type comparer struct {
	comparison
	a, b    run
	la, lb  map[string]bool      // the names each function declares
	own     map[string]bool      // the names b declares
	fields  map[string]int       // the fields of b no value stands for, by kind
	renamed map[any]any          // a's own variables, or their names, to b's
	seen    map[string]bool      // the pairs of spellings in places
	given   map[string]token.Pos // where b has set a field on every way on
	follows bool                 // either copy has statements after it
	step    []ast.Node           // the nodes of b's statement being compared
	holder  *types.Var           // the variable of the last field in reads or sets
}

// compare lists where a and b differ in more than each function's own names,
// each pair of spellings once.
func compare(a, b run) *comparison {
	c := &comparer{a: a, b: b, la: locals(a.fd), lb: locals(b.fd), comparison: comparison{vars: map[*types.Var]*types.Var{}},
		own: declared(b.stmts), fields: accessors(b.stmts), renamed: map[any]any{}, seen: map[string]bool{}, given: map[string]token.Pos{}, follows: !a.ends(false) || !b.ends(false)}
	if len(a.stmts) != len(b.stmts) {
		// One side was widened by a run the other holds once.
		c.places = append(c.places, place{kind: other})
		return &c.comparison
	}
	for i := range a.stmts {
		c.stmt(a.stmts[i], b.stmts[i])
	}
	return &c.comparison
}

// note adds p, unless its two spellings are in places already.
func (c *comparer) note(p place, key string) {
	if !c.seen[key] {
		c.seen[key] = true
		c.places = append(c.places, p)
	}
}

// stmt compares two statements.
func (c *comparer) stmt(a, b ast.Stmt) {
	xs, ys := leaves(c.a.fset, []ast.Stmt{a}), leaves(c.b.fset, []ast.Stmt{b})
	ha, _ := shape(a)
	hb, _ := shape(b)
	if ha != hb || len(xs) != len(ys) {
		c.places = append(c.places, place{line: c.b.line(b.Pos()), kind: other})
		return
	}
	p, q := inStep(a, b)
	c.step = q
	calls := append(c.calls(p, q), c.beside(p, q)...)
	calls = append(calls, structs(q)...)
	names, same := typeNames(b), c.sameDecls(p, q)
	for k, x := range xs {
		y := ys[k]
		if y.ident && same[y.pos] || slices.ContainsFunc(calls, func(n ast.Node) bool { return n.Pos() <= y.pos && y.pos < n.End() }) {
			continue
		}
		c.leaf(x, y, names)
	}
	c.typed(p, q, calls)
}

// returns reports whether n is part of a return of b's.
func (c *comparer) returns(n ast.Node) bool {
	return slices.ContainsFunc(c.step, func(s ast.Node) bool {
		ret, ok := s.(*ast.ReturnStmt)
		return ok && ret.Pos() <= n.Pos() && n.End() <= ret.End()
	})
}

// beside are the results, of the nodes q in step with p, that each caller
// writes itself: those beside an error that both copies return early.
func (c *comparer) beside(p, q []ast.Node) []ast.Node {
	var out []ast.Node
	for i, n := range q {
		y, ok := n.(*ast.ReturnStmt)
		x, isRet := p[i].(*ast.ReturnStmt)
		if c.follows && ok && isRet && len(y.Results) > 1 && c.a.fails(x) && c.b.fails(y) {
			for _, e := range y.Results[:len(y.Results)-1] {
				out = append(out, e)
			}
		}
	}
	return out
}

// structs are the struct types nodes spell out: typed compares the types of
// the variables they declare.
func structs(nodes []ast.Node) []ast.Node {
	return slices.DeleteFunc(slices.Clone(nodes), func(n ast.Node) bool { return kindOf(n) != "*ast.StructType" })
}

// inStep is the nodes of two statements of one shape, pair by pair: those
// of a composite literal, or of a switch's clauses, only when all match.
func inStep(a, b ast.Stmt) (p, q []ast.Node) {
	p, q = flat(a), flat(b)
	if slices.EqualFunc(p, q, alike) {
		return p, q
	}
	return shallow(a), shallow(b)
}

// shallow is flat but for what shape does not read.
func shallow(s ast.Stmt) []ast.Node {
	tables := clauseBlocks(s)
	var out []ast.Node
	ast.Inspect(s, func(x ast.Node) bool {
		switch n := x.(type) {
		case nil, *ast.CommentGroup:
			return false
		case *ast.BlockStmt:
			if tables[n] {
				return false
			}
		case *ast.CompositeLit:
			return false
		}
		out = append(out, x)
		return true
	})
	return out
}

// leaf compares x of a with y of b. names are the positions of b's
// statement that spell a type.
func (c *comparer) leaf(x, y leaf, names map[token.Pos]bool) {
	kind := value
	p := place{line: c.b.line(y.pos), here: y.text, there: x.text}
	switch {
	case x.node != nil && y.node != nil:
		if c.same(x.node, y.node) || c.sameLit(x.node, y.node) || c.clauses(x.node, y.node) {
			return
		}
		if _, table := y.node.(*ast.BlockStmt); table {
			c.places = append(c.places, place{line: p.line, kind: other})
			return
		}
		tx, ty := litType(c.a.fset, x.node), litType(c.b.fset, y.node)
		if c.oneType(x.node, y.node) {
			tx = ty
		}
		p.lit = ty
		switch {
		case tx != ty && empty(x.node) && empty(y.node):
			kind, p.here, p.there = typ, ty, tx
			if c.returns(y.node) {
				c.zeros = true
			} else {
				c.whole = true
			}
		case tx != ty || c.usesInner(y.node):
			kind = accessor // no type parameter has fields to set
		}
	case x.ident && y.ident && (c.sameName(x, y) || c.twoVars(x.id, y.id) || x.text == "_" || y.text == "_") || x.text == y.text && !c.ownOne(x, y):
		return
	case x.str && y.str:
		word := "word\x00" + middles(x.text, y.text)
		if !strings.HasPrefix(word, "word\x00\x00") && !strings.HasSuffix(word, "\x00") && c.seen[word] && !c.seen[p.there+"\x00"+p.here] {
			c.seen[p.there+"\x00"+p.here] = true
			c.words++
			return
		}
		c.seen[word] = true
	case names[y.pos]:
		kind = typ
	case c.mayNotCopy(y):
		kind = locked
	case c.innerName(c.b, y) || c.innerName(c.a, x):
		kind = accessor // no caller has it to pass
	case x.pkg && y.pkg && !c.la[x.text] && !c.lb[y.text]:
		kind = call
	case y.sel && c.fields[y.text] != value:
		kind = c.fields[y.text]
	}
	p.kind = kind
	c.note(p, p.there+"\x00"+p.here)
}

// mayNotCopy reports whether y names a variable or field that must not be
// copied once used (see pins).
func (c *comparer) mayNotCopy(y leaf) bool {
	if !y.ident {
		return false
	}
	v, ok := c.b.object(y.id).(*types.Var)
	return ok && pins(v.Type(), nil)
}

// innerName reports whether x names a variable r itself declares.
func (c *comparer) innerName(r run, x leaf) bool {
	if !x.ident {
		return false
	}
	v := r.variable(x.id)
	return v != nil && r.inside(v)
}

// twoVars reports whether x and y are package variables of two types, which
// typed compares.
func (c *comparer) twoVars(x, y *ast.Ident) bool {
	vx, ok := c.a.object(x).(*types.Var)
	vy, isVar := c.b.object(y).(*types.Var)
	return ok && isVar && !vx.IsField() && !vy.IsField() && !sameType(vx.Type(), vy.Type())
}

func empty(n ast.Node) bool {
	lit, ok := n.(*ast.CompositeLit)
	return ok && len(lit.Elts) == 0
}

// usesInner reports whether n reads a variable b declares, which its
// callers do not have: no argument can hold n's value.
func (c *comparer) usesInner(n ast.Node) bool {
	keys := map[ast.Node]bool{}
	return slices.ContainsFunc(flat(n), func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.KeyValueExpr:
			keys[x.Key] = true
		case *ast.SelectorExpr:
			keys[x.Sel] = true
		case *ast.Ident:
			return !keys[x] && c.own[x.Name]
		}
		return false
	})
}

// sameName reports whether x and y are one name, or each function's own for
// one variable.
func (c *comparer) sameName(x, y leaf) bool {
	if !c.la[x.text] || !c.lb[y.text] || x.sel || y.sel {
		return x.text == y.text
	}
	var from, to any = x.text, y.text
	if x.id != nil && y.id != nil {
		if vx, vy := c.a.variable(x.id), c.b.variable(y.id); vx != nil && vy != nil {
			if c.a.inside(vx) && c.b.inside(vy) && x.text == y.text {
				c.renamed[vx] = vy // so that one swapped for another later differs
				return true
			}
			from, to = vx, vy
		}
	}
	was, ok := c.renamed[from]
	if !ok {
		c.renamed[from], was = to, to
	}
	return was == to
}

// ownOne reports whether x and y are names both functions declare, whose
// spelling says nothing.
func (c *comparer) ownOne(x, y leaf) bool {
	return x.ident && y.ident && !x.sel && !y.sel && c.la[x.text] && c.lb[y.text]
}

// same reports whether two nodes leaves keeps whole, composite literals or
// a switch's clauses, are alike but for each function's own names.
func (c *comparer) same(x, y ast.Node) bool {
	return slices.EqualFunc(flat(x), flat(y), func(p, q ast.Node) bool {
		if id, ok := p.(*ast.Ident); ok {
			other, ok := q.(*ast.Ident)
			return ok && c.sameName(leaf{text: id.Name, id: id}, leaf{text: other.Name, id: other})
		}
		lit, ok := p.(*ast.BasicLit)
		return alike(p, q) && (!ok || lit.Value == q.(*ast.BasicLit).Value)
	})
}

// sameLit is same for two literals of one type under two names, as a
// package and its importer spell it.
func (c *comparer) sameLit(x, y ast.Node) bool {
	p, ok := x.(*ast.CompositeLit)
	q, isLit := y.(*ast.CompositeLit)
	return ok && isLit && c.oneType(p, q) && slices.EqualFunc(p.Elts, q.Elts, func(p, q ast.Expr) bool { return c.same(p, q) })
}

func (c *comparer) oneType(x, y ast.Node) bool {
	p, ok := x.(ast.Expr)
	q, isExpr := y.(ast.Expr)
	if !ok || !isExpr {
		return false
	}
	tx, ty := c.a.info.TypeOf(p), c.b.info.TypeOf(q)
	return tx != nil && ty != nil && sameType(tx, ty)
}

// alike reports whether p and q are of one kind and operator.
func alike(p, q ast.Node) bool {
	switch p := p.(type) {
	case *ast.BasicLit:
		q, ok := q.(*ast.BasicLit)
		return ok && p.Kind == q.Kind
	case *ast.BinaryExpr:
		q, ok := q.(*ast.BinaryExpr)
		return ok && p.Op == q.Op
	case *ast.UnaryExpr:
		q, ok := q.(*ast.UnaryExpr)
		return ok && p.Op == q.Op
	case *ast.AssignStmt:
		q, ok := q.(*ast.AssignStmt)
		return ok && p.Tok == q.Tok
	case *ast.IncDecStmt:
		q, ok := q.(*ast.IncDecStmt)
		return ok && p.Tok == q.Tok
	case *ast.BranchStmt:
		q, ok := q.(*ast.BranchStmt)
		return ok && p.Tok == q.Tok
	}
	return kindOf(p) == kindOf(q)
}

// flat is the nodes under n in order.
func flat(n ast.Node) []ast.Node {
	var out []ast.Node
	ast.Inspect(n, func(x ast.Node) bool {
		switch x.(type) {
		case nil, *ast.CommentGroup:
			return false
		}
		out = append(out, x)
		return true
	})
	return out
}

// clauses compares two blocks of clauses, clause by clause, and reports
// false, having noted nothing, when they are not of one shape.
func (c *comparer) clauses(x, y ast.Node) bool {
	xb, ok := x.(*ast.BlockStmt)
	yb, isBlock := y.(*ast.BlockStmt)
	if !ok || !isBlock || len(xb.List) != len(yb.List) {
		return false
	}
	var as, bs [][]ast.Stmt
	for i := range xb.List {
		as, bs = append(as, clauseStmts(xb.List[i])), append(bs, clauseStmts(yb.List[i]))
		if !slices.EqualFunc(as[i], bs[i], func(p, q ast.Stmt) bool {
			hp, _ := shape(p)
			hq, _ := shape(q)
			return hp == hq
		}) {
			return false
		}
	}
	for i := range as {
		for j := range as[i] {
			c.stmt(as[i][j], bs[i][j])
		}
	}
	return true
}

// clauseStmts is what a clause tests and runs, each as a statement.
func clauseStmts(s ast.Stmt) []ast.Stmt {
	var out []ast.Stmt
	switch s := s.(type) {
	case *ast.CaseClause:
		for _, e := range s.List {
			out = append(out, &ast.ExprStmt{X: e})
		}
	case *ast.CommClause:
		if s.Comm != nil {
			out = append(out, s.Comm)
		}
	}
	return append(out, clauseBody(s)...)
}

func litType(fset *token.FileSet, n ast.Node) string {
	if lit, ok := n.(*ast.CompositeLit); ok && lit.Type != nil {
		return source(fset, lit.Type)
	}
	return ""
}

// typeNames are the positions of the names under s that spell a type.
func typeNames(s ast.Stmt) map[token.Pos]bool {
	out := map[token.Pos]bool{}
	mark := func(e ast.Expr) {
		if e == nil {
			return
		}
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				out[id.Pos()] = true
			}
			return true
		})
	}
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			mark(n.Type)
		case *ast.Field:
			mark(n.Type)
		case *ast.TypeAssertExpr:
			mark(n.Type)
		case *ast.ArrayType:
			mark(n)
		case *ast.MapType:
			mark(n)
		case *ast.CallExpr:
			if (isIdent(n.Fun, "make") || isIdent(n.Fun, "new")) && len(n.Args) > 0 {
				mark(n.Args[0])
			}
		}
		return true
	})
	return out
}

// accessors maps the fields of stmts that no one value stands for to what
// does: a func for one read from two values (a.Name < b.Name, or out[i].Name
// < out[j].Name) or from a variable stmts declare, which no caller has, and
// a pointer for one set. One set in a value stmts make too takes a func: the
// caller has no address of it before (c.Opt = new(T); c.Opt.N = 1).
func accessors(stmts []ast.Stmt) map[string]int {
	out, from, inner := map[string]int{}, map[string]string{}, declared(stmts)
	made, within := map[string]bool{}, map[string]string{}
	set := func(e ast.Expr) {
		e = ast.Unparen(e)
		made[types.ExprString(e)] = true
		if sel, ok := e.(*ast.SelectorExpr); ok {
			out[sel.Sel.Name] = max(out[sel.Sel.Name], field)
			within[sel.Sel.Name] = types.ExprString(sel.X)
		}
	}
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, e := range n.Lhs {
					set(e)
				}
			case *ast.IncDecStmt:
				set(n.X)
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					set(n.X)
				}
			case *ast.SelectorExpr:
				base := types.ExprString(n.X)
				if was := from[n.Sel.Name]; was != "" && was != base || inner[identName(root(n.X))] {
					out[n.Sel.Name] = accessor
				}
				from[n.Sel.Name] = base
			}
			return true
		})
	}
	for name, base := range within {
		if made[base] {
			out[name] = accessor
		}
	}
	return out
}

// root is the expression e is a field of, at some depth, or is.
func root(e ast.Expr) ast.Expr {
	for {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok {
			return ast.Unparen(e)
		}
		e = sel.X
	}
}
