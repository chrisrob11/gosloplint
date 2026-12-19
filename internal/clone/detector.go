// Package clone finds copied code: runs of statements with the same syntax
// tree shape, names and literal values aside, long enough that one function
// both places call was the better choice. The dupl analyzer runs it over one
// package; `gosloplint dupl` runs it over many, which no analysis pass can.
//
// The shape of a statement is the sequence of its node kinds, with each
// operator, assignment and branch token and each literal kind kept, so
// `a := x + 1` and `b := y + 2` match and `a := x - 1` does not. A composite
// literal is one node, whatever it holds, and so is a switch's or select's
// block of clauses: a clause's body is compared on its own. A clone is a run
// of consecutive statements of one block whose shapes, summed, reach the
// minimum node and statement counts (a run of bare calls is compared by
// its literal values and called names too); a pair of such runs is
// reported once per pair of enclosing declarations, each side widened to
// cover every run the pair shares without the two sides overlapping. Two
// lists of one function, small statements of one shape, are not paired.
package clone

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"hash/fnv"
	"slices"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/header"
	"github.com/chrisrob11/gosloplint/internal/reason"
)

// Directive is the line that, followed by a reason, in a function's doc
// comment leaves the function out. Without a reason it does nothing.
const Directive = "//gosloplint:dupl-ok"

// minUniform is the fewest statements of one shape that make a run a list:
// each is under half the minimum size, an entry, where one or two that
// reach it are blocks a helper should take.
const minUniform = 3

// Detector collects the statement runs of the files added to it.
type Detector struct {
	fset   *token.FileSet
	cfg    Config
	byHash map[uint64][]Span
	group  func(file string) string
	funcs  decls
}

// GroupBy sets the groups Clones prefers when it picks the copy a later
// one is reported against. The dupl command groups by package, so it pairs
// a copy within a package as the analyzer does.
func (d *Detector) GroupBy(group func(file string) string) {
	d.group = group
}

// NewDetector returns a Detector reading positions from fset, with cfg's
// minimums.
func NewDetector(fset *token.FileSet, cfg Config) *Detector {
	return &Detector{fset: fset, cfg: cfg, byHash: map[uint64][]Span{}, funcs: decls{}}
}

// Add reads the function bodies of f, a file of package pkg that info holds
// the types of; what info leaves out is compared by its spelling. A generated file is skipped; which
// files to add is otherwise the caller's choice (Config.Includes, and
// header.Forked for a fork of the standard library).
func (d *Detector) Add(f *ast.File, pkg string, info *types.Info) {
	if header.Generated(f, d.fset.Position(f.Package).Filename) {
		return
	}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil || exempt(fd) {
			continue
		}
		name := declName(fd)
		if fd.Recv == nil {
			d.funcs[pkg+"."+name] = Span{fd: fd, pkg: pkg, info: info}
		}
		eachStmtList(fd.Body, func(list []ast.Stmt) {
			d.windows(Span{Decl: name, fn: fd.Pos(), fd: fd, block: list, pkg: pkg, info: info})
		})
	}
}

// Clones returns every clone among the files added, sorted by the later
// occurrence's position, each copy paired once with the copy earliest
// picks. The pairs of one pair of declarations fold into one clone, each
// side widened by the runs of the same two blocks (the earlier by the
// counterpart run, see counterpart); a run of another block is one more
// copy (see Clone.more), never a widening. Sides never overlap, and a
// clone one function cannot share well is narrowed to the part it can, or
// dropped (see shareable and worth).
func (d *Detector) Clones() []Clone {
	var pairs []Clone
	for _, ws := range d.byHash {
		ws = slices.SortedFunc(slices.Values(ws), Span.compare)
		for y := 1; y < len(ws); y++ {
			if x := d.earliest(ws[:y], ws[y]); x >= 0 {
				pairs = append(pairs, Clone{A: ws[x], B: ws[y]})
			}
		}
	}
	slices.SortFunc(pairs, func(p, q Clone) int {
		return cmp.Or(p.A.compare(q.A), p.B.compare(q.B))
	})
	found := map[string]int{}
	var out []Clone
	for _, c := range pairs {
		k, ok := found[c.key()]
		if !ok {
			found[c.key()] = len(out)
			c.diff, c.shift = newDifference(), c.B.at-c.A.at
			c.diff.add(d.fset, c.A, c.B)
			out = append(out, c)
			continue
		}
		if !c.A.sameBlock(out[k].A) || !c.B.sameBlock(out[k].B) {
			out[k].addMore(c)
			continue
		}
		if c.B.at-c.A.at == out[k].shift {
			out[k].diff.add(d.fset, c.A, c.B)
		} else if a, ok := d.counterpart(c.A, c.B.at-out[k].shift, len(c.B.stmts)); ok {
			c.A = a
		}
		if a, b := out[k].A.widen(c.A), out[k].B.widen(c.B); !a.overlaps(b) {
			out[k].A, out[k].B = a, b
		}
	}
	out = slices.DeleteFunc(out, func(c Clone) bool { return c.perType(d.fset) || c.deliberate() })
	kept := out[:0]
	for _, c := range out {
		c.settleMore()
		if d.advise(&c) {
			kept = append(kept, c)
		}
	}
	out = kept
	slices.SortFunc(out, func(p, q Clone) int {
		return cmp.Or(p.B.compare(q.B), p.A.compare(q.A))
	})
	return out
}

// counterpart is the run of n statements at index at of a's block, the
// statements a run further into a list of one shape copies; false when the
// block has no such run.
func (d *Detector) counterpart(a Span, at, n int) (Span, bool) {
	if at < 0 || at+n > len(a.block) || n == 0 {
		return a, false
	}
	stmts := a.block[at : at+n]
	a.Pos, a.at, a.stmts = stmts[0].Pos(), at, stmts
	a.Start, a.End = d.fset.Position(stmts[0].Pos()).Line, d.fset.Position(stmts[n-1].End()).Line
	return a, true
}

// earliest is the index in before, sorted by position, of the copy b is
// reported against: the first that b neither overlaps nor shares a
// function's lists with, of b's group when one is; -1 when there is none.
func (d *Detector) earliest(before []Span, b Span) int {
	first := -1
	for x, a := range before {
		if a.overlaps(b) || a.lists(b) {
			continue
		}
		if d.group == nil || d.group(a.File) == d.group(b.File) {
			return x
		}
		if first < 0 {
			first = x
		}
	}
	return first
}

// windows records, for each statement of in's block, the shortest run starting
// there that reaches both minimums. A run whose every statement is a bare
// call or a guarded one is recorded by its literal values and the names it
// calls as well as its shape: two flag blocks match only when they register
// the same flags.
func (d *Detector) windows(in Span) {
	fd, list := in.fd, in.block
	minNodes, minStmts := d.cfg.minNodes(), d.cfg.minStatements()
	if len(list) > 0 && list[0] == fd.Body.List[0] && delegation(list, minNodes) {
		return
	}
	sums := make([]uint64, len(list))
	sizes := make([]int, len(list))
	// calls[k] counts the plain calls among the first k statements; spelled
	// holds each one's literal values and called names.
	calls := make([]int, len(list)+1)
	spelled := make([]uint64, len(list))
	for k, s := range list {
		sums[k], sizes[k] = shape(s)
		calls[k+1] = calls[k]
		if bareCall(s) || guardedCall(s) {
			calls[k+1]++
			spelled[k] = spelling(s)
		}
	}
	for i := range list {
		h, n := fnv.New64a(), 0
		for j := i; j < len(list); j++ {
			h.Write(binary.LittleEndian.AppendUint64(nil, sums[j]))
			if n += sizes[j]; n < minNodes || j-i+1 < minStmts {
				continue
			}
			if calls[j+1]-calls[i] == j-i+1 {
				for _, v := range spelled[i : j+1] {
					h.Write(binary.LittleEndian.AppendUint64(nil, v))
				}
			}
			start := d.fset.Position(list[i].Pos())
			span := in
			span.File, span.Pos, span.Start, span.End = start.Filename, list[i].Pos(), start.Line, d.fset.Position(list[j].End()).Line
			span.list = j-i+1 >= minUniform && !slices.ContainsFunc(sums[i:j+1], func(s uint64) bool { return s != sums[i] })
			span.stmts, span.at = list[i:j+1], i
			k := h.Sum64()
			d.byHash[k] = append(d.byHash[k], span)
			break
		}
	}
}

// delegation reports whether body, a function's, only hands its work to a
// shared helper: one call passes function literals of two statements or
// fewer, as a statement, the value assigned or the result returned; the
// rest are calls for effect (a log line) and a return of plain values; and
// it reaches minNodes only with the literals' bodies. Such functions are
// thin typed wrappers of one generic helper: the copy is already shared. A
// longer literal is a block of its own, and its copy is reported.
func delegation(body []ast.Stmt, minNodes int) bool {
	n, outside := 0, 0
	for _, s := range body {
		switch {
		case delegates(s):
			n++
		case effectCall(s) || plainReturn(s):
		default:
			return false
		}
		ast.Inspect(s, func(x ast.Node) bool {
			if x != nil {
				outside++
			}
			_, lit := x.(*ast.FuncLit)
			return !lit
		})
	}
	return n == 1 && outside < minNodes
}

// delegates reports whether s is a call, the one value it assigns or the
// one result it returns being one, whose function is a name or a field,
// instantiated or not, and whose arguments are plain, a function literal
// among them and none of more than two statements.
func delegates(s ast.Stmt) bool {
	var e ast.Expr
	switch s := s.(type) {
	case *ast.ExprStmt:
		e = s.X
	case *ast.AssignStmt:
		if len(s.Rhs) == 1 {
			e = s.Rhs[0]
		}
	case *ast.ReturnStmt:
		if len(s.Results) == 1 {
			e = s.Results[0]
		}
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	fun := call.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	lits := 0
	for _, a := range call.Args {
		if !plainArg(a) {
			return false
		}
		if lit, ok := a.(*ast.FuncLit); ok {
			if len(lit.Body.List) > 2 {
				return false
			}
			lits++
		}
	}
	return callee(fun) && lits > 0
}

// effectCall reports whether s is a call made for its effect with no
// function literal in it: a log line.
func effectCall(s ast.Stmt) bool {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return false
	}
	if _, ok := es.X.(*ast.CallExpr); !ok {
		return false
	}
	lit := false
	ast.Inspect(es, func(x ast.Node) bool {
		_, isLit := x.(*ast.FuncLit)
		lit = lit || isLit
		return !lit
	})
	return !lit
}

// plainReturn reports whether s returns plain values: names, literals or
// fields.
func plainReturn(s ast.Stmt) bool {
	r, ok := s.(*ast.ReturnStmt)
	return ok && !slices.ContainsFunc(r.Results, func(e ast.Expr) bool { return !plainArg(e) })
}

// spelling hashes the literal values in s and the name of each function it
// calls; a statement without a literal, `r.Unregister(m.hits)`, is a list
// of names, so it hashes every name in it.
func spelling(s ast.Stmt) uint64 {
	spelled, names := fnv.New64a(), fnv.New64a()
	literal := false
	ast.Inspect(s, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.BasicLit:
			literal = true
			spelled.Write([]byte(x.Value + ";"))
		case *ast.Ident:
			names.Write([]byte(x.Name + ";"))
		case *ast.CallExpr:
			switch f := x.Fun.(type) {
			case *ast.Ident:
				spelled.Write([]byte(f.Name + "("))
			case *ast.SelectorExpr:
				spelled.Write([]byte(f.Sel.Name + "("))
			}
		}
		return true
	})
	if literal {
		return spelled.Sum64()
	}
	return names.Sum64()
}

// bareCall reports whether s is a call made for its effect whose arguments
// are each a name, a literal, a field or the address of one: a flag
// registration, a route, a setter. A run of those matches another of the
// same length on node kinds alone: it is data spelled as calls, a copy only
// when it is spelled alike.
func bareCall(s ast.Stmt) bool {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*ast.CallExpr)
	return ok && plainCall(call)
}

// guardedCall reports whether s is `if err := f(x); err != nil { return err }`
// around a call bareCall accepts, with nothing else in it. A chain of those,
// one per step, matches any other chain of as many steps.
func guardedCall(s ast.Stmt) bool {
	is, ok := s.(*ast.IfStmt)
	if !ok || is.Else != nil || len(is.Body.List) != 1 {
		return false
	}
	init, ok := is.Init.(*ast.AssignStmt)
	if !ok || len(init.Lhs) != 1 || len(init.Rhs) != 1 {
		return false
	}
	call, ok := init.Rhs[0].(*ast.CallExpr)
	if !ok || !plainCall(call) {
		return false
	}
	cond, ok := is.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ || !isIdent(cond.X, identName(init.Lhs[0])) || !isIdent(cond.Y, "nil") {
		return false
	}
	ret, ok := is.Body.List[0].(*ast.ReturnStmt)
	return ok && !slices.ContainsFunc(ret.Results, func(r ast.Expr) bool {
		c, isCall := r.(*ast.CallExpr)
		return !plainArg(r) && (!isCall || !plainCall(c))
	})
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func isIdent(e ast.Expr, name string) bool { return name != "" && identName(e) == name }

// plainCall reports whether call's function is a name or a chain of fields
// and plain calls, and its arguments are plain.
func plainCall(call *ast.CallExpr) bool {
	return callee(call.Fun) && !slices.ContainsFunc(call.Args, func(a ast.Expr) bool { return !plainArg(a) })
}

func callee(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return callee(e.X)
	case *ast.CallExpr:
		return plainCall(e)
	}
	return false
}

// plainArg reports whether e is a name, a literal, a field or its address,
// or a string joined from those and a string literal (a flag's help text).
func plainArg(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit, *ast.Ident, *ast.CompositeLit, *ast.FuncLit:
		return true
	case *ast.SelectorExpr:
		return plainArg(e.X)
	case *ast.UnaryExpr:
		return e.Op == token.AND && plainArg(e.X)
	case *ast.BinaryExpr:
		plain, text := joined(e)
		return plain && text
	}
	return false
}

// joined reports whether e is plain arguments joined by +, and holds text.
func joined(e ast.Expr) (plain, text bool) {
	b, ok := e.(*ast.BinaryExpr)
	if !ok {
		lit, isLit := e.(*ast.BasicLit)
		return plainArg(e), isLit && lit.Kind == token.STRING
	}
	if b.Op != token.ADD {
		return false, false
	}
	xPlain, xText := joined(b.X)
	yPlain, yText := joined(b.Y)
	return xPlain && yPlain, xText || yText
}

// shape hashes a statement's node kinds, operators and literal kinds, and
// counts its nodes.
func shape(s ast.Stmt) (uint64, int) {
	h, n := fnv.New64a(), 0
	put := func(s string) { h.Write([]byte(s)) }
	tables := clauseBlocks(s)
	ast.Inspect(s, func(x ast.Node) bool {
		switch x.(type) {
		case nil, *ast.CommentGroup:
			return false // a comment beside a declaration is not its shape
		}
		n++
		put(fmt.Sprintf("%T", x))
		switch x := x.(type) {
		case *ast.BlockStmt:
			if tables[x] {
				put(";")
				return false
			}
		case *ast.BinaryExpr:
			put(x.Op.String())
		case *ast.UnaryExpr:
			put(x.Op.String())
		case *ast.AssignStmt:
			put(x.Tok.String())
		case *ast.IncDecStmt:
			put(x.Tok.String())
		case *ast.BranchStmt:
			put(x.Tok.String())
		case *ast.BasicLit:
			put(x.Kind.String())
		case *ast.CompositeLit:
			// A literal is data: two tables of one shape are not one
			// decision made twice.
			put(";")
			return false
		}
		put(";")
		return true
	})
	return h.Sum64(), n
}

// eachStmtList calls visit with every statement list under body: blocks,
// including those of function literals, and the bodies of switch and select
// clauses. A switch's own block, its list of clauses, is a dispatch table
// rather than a run of statements, and is left out.
func eachStmtList(body *ast.BlockStmt, visit func([]ast.Stmt)) {
	clauses := clauseBlocks(body)
	ast.Inspect(body, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.BlockStmt:
			if !clauses[x] {
				visit(x.List)
			}
		case *ast.CaseClause:
			visit(x.Body)
		case *ast.CommClause:
			visit(x.Body)
		}
		return true
	})
}

// clauseBlocks returns the blocks under n that hold a switch's or a
// select's clauses.
func clauseBlocks(n ast.Node) map[*ast.BlockStmt]bool {
	out := map[*ast.BlockStmt]bool{}
	ast.Inspect(n, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.SwitchStmt:
			out[x.Body] = true
		case *ast.TypeSwitchStmt:
			out[x.Body] = true
		case *ast.SelectStmt:
			out[x.Body] = true
		}
		return true
	})
	return out
}

// exempt reports whether fd's doc carries Directive with a reason that says something.
func exempt(fd *ast.FuncDecl) bool {
	if fd.Doc == nil {
		return false
	}
	for _, c := range fd.Doc.List {
		if why, ok := strings.CutPrefix(c.Text, Directive); ok && strings.TrimSpace(why) != "" && !reason.Vacuous(why) {
			return true
		}
	}
	return false
}

// declName is a function's name, or Type.Method for a method.
func declName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fd.Name.Name
		default:
			return fd.Name.Name
		}
	}
}
