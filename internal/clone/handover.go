package clone

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// nodesPerValue is how many syntax nodes a run must have for each value one
// function of it is handed or hands back: a run of the default minimum size
// may have three. With more, the parameter list and the calls are as long
// as what they replace, and harder to read.
const nodesPerValue = 20

// The kinds of a place where two copies differ, by what a shared function
// takes to tell them apart.
const (
	value    = iota // a value: one parameter
	accessor        // a value only the run can read, or a field it sets: a func parameter
	call            // a function called, or its package: a func parameter
	typ             // a type: a type parameter
	other           // the statements do not match: nothing can be passed
)

// place is a line of the later copy where the two differ; said is how, ""
// when the statements there are of two shapes, and here and there the two
// spellings.
type place struct {
	line        int
	kind        int
	here, there string
	nilTest     bool // what differs is compared with nil
}

func (p place) said() string {
	if p.kind == other {
		return ""
	}
	return "`" + brief(p.here) + "` here, `" + brief(p.there) + "` there"
}

// comparer reads two runs side by side.
type comparer struct {
	a, b    run
	la, lb  map[string]bool   // the names each function declares
	inner   map[string]bool   // the names b declares
	fields  map[string]bool   // the fields of b no one value stands for
	renamed map[string]string // a's own names to b's
	seen    map[string]bool   // the pairs of spellings in places
	places  []place
}

// differences lists where a and b, of as many statements, differ in more
// than each function's own names, each pair of spellings once.
func differences(a, b run) []place {
	c := &comparer{a: a, b: b, la: locals(a.fd), lb: locals(b.fd),
		inner: declared(b.stmts), fields: accessors(b.stmts), renamed: map[string]string{}, seen: map[string]bool{}}
	for i := range a.stmts {
		c.stmts(a.stmts[i:i+1], b.stmts[i:i+1])
	}
	return c.places
}

// stmts compares two lists of as many statements.
func (c *comparer) stmts(a, b []ast.Stmt) {
	for i := range a {
		xs, ys := leaves(c.a.fset, a[i:i+1]), leaves(c.b.fset, b[i:i+1])
		ha, _ := shape(a[i])
		hb, _ := shape(b[i])
		if ha != hb || len(xs) != len(ys) {
			c.places = append(c.places, place{line: c.b.line(b[i].Pos()), kind: other})
			continue
		}
		types := typeNames(b[i])
		for k, x := range xs {
			c.leaf(x, ys[k], types)
		}
	}
}

// leaf compares x of a with y of b. types are the names of b's statement in
// a type.
func (c *comparer) leaf(x, y leaf, types map[token.Pos]bool) {
	kind := value
	switch {
	case x.node != nil && y.node != nil:
		if c.same(x.node, y.node) || c.clauses(x.node, y.node) {
			return
		}
		if _, table := y.node.(*ast.BlockStmt); table {
			c.places = append(c.places, place{line: c.b.line(y.pos), kind: other})
			return
		}
		if litType(c.a.fset, x.node) != litType(c.b.fset, y.node) {
			kind = typ
		} else if c.usesInner(y.node) {
			kind = accessor
		}
	case x.ident && y.ident && c.sameName(x, y) || x.text == y.text && !c.ownOne(x, y):
		return
	case types[y.pos]:
		kind = typ
	case x.called && y.called || x.pkg && y.pkg && !c.la[x.text] && !c.lb[y.text]:
		kind = call
	case y.sel && c.fields[y.text]:
		kind = accessor
	}
	key := x.text + "\x00" + y.text
	if kind == call && x.pkg {
		key += "\x00" + y.sub // one package for another is a func per function called
	}
	if c.seen[key] {
		return
	}
	c.seen[key] = true
	c.places = append(c.places, place{line: c.b.line(y.pos), kind: kind, here: y.text, there: x.text, nilTest: x.nilTest && y.nilTest})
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
			return !keys[x] && c.inner[x.Name]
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
	was, ok := c.renamed[x.text]
	if !ok {
		c.renamed[x.text], was = y.text, y.text
	}
	return was == y.text
}

// ownOne reports whether x and y are names both functions declare, whose
// spelling says nothing.
func (c *comparer) ownOne(x, y leaf) bool {
	return x.ident && y.ident && !x.sel && !y.sel && c.la[x.text] && c.lb[y.text]
}

// same reports whether two nodes leaves keeps whole, composite literals or
// a switch's clauses, are alike but for each function's own names.
func (c *comparer) same(x, y ast.Node) bool {
	xs, ys := flat(x), flat(y)
	return slices.EqualFunc(xs, ys, func(p, q ast.Node) bool {
		if fmt.Sprintf("%T", p) != fmt.Sprintf("%T", q) {
			return false
		}
		switch p := p.(type) {
		case *ast.Ident:
			return c.sameName(leaf{text: p.Name}, leaf{text: q.(*ast.Ident).Name})
		case *ast.BasicLit:
			return p.Value == q.(*ast.BasicLit).Value
		case *ast.BinaryExpr:
			return p.Op == q.(*ast.BinaryExpr).Op
		case *ast.UnaryExpr:
			return p.Op == q.(*ast.UnaryExpr).Op
		case *ast.AssignStmt:
			return p.Tok == q.(*ast.AssignStmt).Tok
		case *ast.BranchStmt:
			return p.Tok == q.(*ast.BranchStmt).Tok
		}
		return true
	})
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
		c.stmts(as[i], bs[i])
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

// accessors are the fields of stmts that no one value stands for: read from
// two values (a.Name < b.Name, or out[i].Name < out[j].Name), read from a
// variable stmts declare, which no caller has, or set.
func accessors(stmts []ast.Stmt) map[string]bool {
	out, from, inner := map[string]bool{}, map[string]string{}, declared(stmts)
	set := func(e ast.Expr) {
		if sel, ok := ast.Unparen(e).(*ast.SelectorExpr); ok {
			out[sel.Sel.Name] = true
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
			case *ast.SelectorExpr:
				base := types.ExprString(n.X)
				if was := from[n.Sel.Name]; was != "" && was != base || inner[rootName(n.X)] {
					out[n.Sel.Name] = true
				}
				from[n.Sel.Name] = base
			}
			return true
		})
	}
	return out
}

// worth reports whether one function can take a and b and read better than
// they do. It can not when a statement of one has no match in the other,
// when they call two functions or more that differ (two steps in common
// order are not one decision), when a goto leaves them, or when the
// function is handed, and hands back, a value for every nodesPerValue nodes
// or fewer.
func (d *Detector) worth(a, b run) bool {
	if len(a.stmts) != len(b.stmts) {
		return false
	}
	calls, handed, nodes := d.methodsOfTwo(a, b), 0, 0
	for _, p := range differences(a, b) {
		switch p.kind {
		case other:
			return false
		case call:
			calls++
		case accessor:
			handed += 2 // a func to write at each call, and to call for the value
		default:
			handed++
		}
	}
	if j := b.jump(); calls > 1 || j != nil && j.Tok == token.GOTO {
		return false
	}
	for _, s := range b.stmts {
		_, n := shape(s)
		nodes += n
	}
	handed += calls + len(b.results(!a.ends(false) || !b.ends(false)))
	return nodes >= handed*nodesPerValue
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
		if sideA.overlaps(sideB) || !d.worth(na, nb) {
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

// declare records the methods and struct types of f.
func (d *Detector) declare(f *ast.File) {
	dir := filepath.Dir(d.fset.Position(f.Package).Filename)
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if t, name, ok := strings.Cut(declName(decl), "."); ok {
				d.methods[dir+"\x00"+t+"."+name] = true
			}
		case *ast.GenDecl:
			for _, sp := range decl.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				key := dir + "\x00" + ts.Name.Name
				for _, fl := range st.Fields.List {
					d.fields[key] = append(d.fields[key], source(d.fset, fl.Type))
				}
			}
		}
	}
}

// pins reports whether a value of type t, as written in a file of dir, must
// not be copied once used: a builder, a buffer, a lock or an atomic, or a
// struct of dir holding one.
func (d *Detector) pins(dir, t string, seen map[string]bool) bool {
	if t == "strings.Builder" || t == "bytes.Buffer" || strings.HasPrefix(t, "sync.") || strings.HasPrefix(t, "atomic.") {
		return true
	}
	key := dir + "\x00" + t
	if seen[key] {
		return false
	}
	seen[key] = true
	return slices.ContainsFunc(d.fields[key], func(f string) bool { return d.pins(dir, f, seen) })
}

// methodsOfTwo counts the methods that a calls on its receiver, and b on
// its own of another type, when each type declares its own: they are two
// functions under one name.
func (d *Detector) methodsOfTwo(a, b run) int {
	ta, ra := receiver(a.fd)
	tb, rb := receiver(b.fd)
	da, db := filepath.Dir(a.fset.Position(a.fd.Pos()).Filename), filepath.Dir(b.fset.Position(b.fd.Pos()).Filename)
	if ra == "" || rb == "" || ta == tb && da == db {
		return 0
	}
	seen := map[string]bool{}
	for _, s := range b.stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && isIdent(sel.X, rb) &&
					d.methods[da+"\x00"+ta+"."+sel.Sel.Name] && d.methods[db+"\x00"+tb+"."+sel.Sel.Name] {
					seen[sel.Sel.Name] = true
				}
			}
			return true
		})
	}
	return len(seen)
}

// receiver is the type and the name of fd's receiver, "" for none.
func receiver(fd *ast.FuncDecl) (t, name string) {
	t, _, ok := strings.Cut(declName(fd), ".")
	if !ok || len(fd.Recv.List[0].Names) == 0 {
		return "", ""
	}
	return t, fd.Recv.List[0].Names[0].Name
}

var (
	copied = regexp.MustCompile(`(?i)\b(duplicat\w*|cop(y|ies|ied)|mirror\w*|twin|re-?implement\w*)\b`)
	// onPurpose matches why a doc comment keeps a copy.
	onPurpose = regexp.MustCompile(`(?i)\b(deliberate\w*|intentional\w*|on purpose|by design|rather than (shar|import)\w*|instead of (shar|import)\w*|` +
		`(import|dependency) cycle|(can ?not|can't|must not|may not|avoids?|without) (import|depend)\w*|in (sync|step|lockstep)|stays? independent)\b`)
)

// deliberate reports whether the doc comment of either copy's function says
// in one sentence that it is a copy and why it stays one: "a package-local
// duplicate of validation's canonicalActor, rather than sharing an import".
func (c Clone) deliberate() bool {
	return slices.ContainsFunc([]*ast.FuncDecl{c.A.fd, c.B.fd}, func(fd *ast.FuncDecl) bool {
		if fd == nil || fd.Doc == nil {
			return false
		}
		doc := strings.Join(strings.Fields(fd.Doc.Text()), " ")
		return slices.ContainsFunc(strings.Split(doc, ". "), func(s string) bool {
			return copied.MatchString(s) && onPurpose.MatchString(s)
		})
	})
}

// giveBack is the note naming the variables of r later statements read. One
// that a function literal of r shares, and that is set again, goes back as
// a pointer while the literal can run, as a copy would leave it and the
// caller each with their own; so does one whose type must not be copied.
func (d *Detector) giveBack(r run, names []string) string {
	var plain, pinned, shared []string
	dir := filepath.Dir(r.fset.Position(r.fd.Pos()).Filename)
	types := valueTypes(r)
	for _, n := range names {
		switch {
		case types[n] != "" && d.pins(dir, types[n], map[string]bool{}):
			pinned = append(pinned, n)
		case r.sharedWithLiteral(n, types[n] != ""):
			shared = append(shared, n)
		default:
			plain = append(plain, n)
		}
	}
	var out []string
	if len(plain) > 0 {
		out = append(out, "return "+list(plain)+", which later statements of the caller read")
	}
	if len(pinned) > 0 {
		out = append(out, "return a pointer to "+strings.Join(pinned, ", ")+", which later statements of the caller read: its type must not be copied once used")
	}
	if len(shared) > 0 {
		out = append(out, "return "+strings.Join(shared, ", ")+", which later statements of the caller read, by pointer if the function "+
			"literal in these lines that uses it can still run then: a copy would leave the two apart")
	}
	return strings.Join(out, "; ")
}

// takes is the note naming the variables of r's function, declared before
// r, that a function of r must take by pointer: "" for none.
func (d *Detector) takes(r run) string {
	whole := r
	whole.stmts = r.body.List
	types, inner := valueTypes(whole), declared(r.stmts)
	dir := filepath.Dir(r.fset.Position(r.fd.Pos()).Filename)
	var out []string
	for _, l := range leaves(r.fset, r.stmts) {
		if t := types[l.text]; l.ident && !l.sel && !inner[l.text] && !slices.Contains(out, l.text) && t != "" && d.pins(dir, t, map[string]bool{}) {
			out = append(out, l.text)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "pass a pointer to " + strings.Join(out, ", ") + ", whose type must not be copied once used"
}

// valueTypes maps each variable r declares with a type, or with a composite
// literal of one, to that type as written.
func valueTypes(r run) map[string]string {
	out := map[string]string{}
	own(r.stmts, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for _, id := range n.Names {
				if n.Type != nil {
					out[id.Name] = source(r.fset, n.Type)
				}
			}
		case *ast.AssignStmt:
			for i, e := range n.Rhs {
				if lit, ok := e.(*ast.CompositeLit); ok && n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) && lit.Type != nil {
					out[identName(n.Lhs[i])] = source(r.fset, lit.Type)
				}
			}
		}
	})
	return out
}

// sharedWithLiteral reports whether a function literal of r uses name, a
// variable declared outside it, that is set in a literal or after r: a
// field of it counts when the variable is a struct, not a pointer to one.
func (r run) sharedWithLiteral(name string, isValue bool) bool {
	is := func(e ast.Expr) bool { return isIdent(e, name) || isValue && rootName(e) == name }
	end := r.stmts[len(r.stmts)-1].End()
	used, set := false, false
	sets := func(n ast.Node, from token.Pos) {
		ast.Inspect(n, func(x ast.Node) bool {
			if x == nil || x.End() <= from {
				return false
			}
			switch x := x.(type) {
			case *ast.AssignStmt:
				if x.Pos() >= from {
					set = set || slices.ContainsFunc(x.Lhs, is)
				}
			case *ast.IncDecStmt:
				set = set || x.Pos() >= from && is(x.X)
			case *ast.UnaryExpr:
				set = set || x.Pos() >= from && x.Op == token.AND && is(x.X)
			}
			return true
		})
	}
	for _, s := range r.stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || locals(&ast.FuncDecl{Type: lit.Type, Body: lit.Body})[name] {
				return true
			}
			if slices.ContainsFunc(flat(lit.Body), func(x ast.Node) bool { e, ok := x.(*ast.Ident); return ok && e.Name == name }) {
				used = true
				sets(lit.Body, lit.Pos())
			}
			return true
		})
	}
	if used {
		sets(r.body, end)
	}
	return used && set
}

// rootName is the variable e is a field of, at some depth, or is.
func rootName(e ast.Expr) string {
	for {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok {
			return identName(ast.Unparen(e))
		}
		e = sel.X
	}
}

// returning is what a call passed as a func needs when the copies call two
// functions of different results.
const returning = ", generic over its result where the two return different types"

// drift is the note naming what places, the differences a shared function
// must be told apart by, are: "" for none.
func drift(places []place) string {
	if len(places) == 0 {
		return ""
	}
	where := fmt.Sprintf("line %d", places[0].line)
	if said := places[0].said(); said != "" {
		where += " (" + said + ")"
	}
	switch n := len(places) - 1; n {
	case 0:
	case 1:
		where += " and one more place"
	default:
		where += fmt.Sprintf(" and %d more places", n)
	}
	has := func(kind int) bool { return slices.ContainsFunc(places, func(p place) bool { return p.kind == kind }) }
	var as []string
	if has(call) {
		as = append(as, "a call as a func"+returning)
	}
	if has(accessor) {
		as = append(as, "a field of, or a value built from, a variable of these lines as a func")
	}
	if has(typ) {
		as = append(as, "a type as a type parameter, not as an interface, in which a nil pointer is not nil")
	}
	note := "the copies differ at " + where + ": take each as a parameter"
	if len(as) > 0 {
		note += " (" + strings.Join(as, "; ") + ")"
	}
	note += ", never one copy's for both"
	if i := slices.IndexFunc(places, func(p place) bool { return p.nilTest }); i >= 0 {
		note += fmt.Sprintf("; leave the nil test of `%s` (line %d) in each copy unless both are of one type: a nil pointer passed as an "+
			"interface is not nil", brief(places[i].here), places[i].line)
	}
	return note
}
