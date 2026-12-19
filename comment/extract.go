package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// A block is worth a function of its own from minExtract statements on,
// nested ones counted: under that a call says as much as the lines did. It
// takes at most maxIn values and gives back at most maxOut, or the call
// is harder to read than the lines.
const (
	minExtract = 6
	maxIn      = 4
	maxOut     = 2
)

// extraction is a block of statements a function could hold, and what that
// function takes, gives back and is a method of.
type extraction struct {
	from, to int
	in, out  []string
	recv     string
	copied   string // the receiver, when the block changes a copy of it
	fails    bool   // a return in the block hands back an error
	results  string // fn's results, when the block ends fn by returning them
}

// String is the instruction: which lines to move, and the function's shape.
func (e extraction) String() string {
	what := "a function"
	switch {
	case e.copied != "":
		what = "a method of *" + e.recv
	case e.recv != "":
		what = "a method of " + e.recv
	}
	var shape []string
	if len(e.in) > 0 {
		shape = append(shape, "taking "+strings.Join(e.in, ", "))
	}
	out, after := e.out, ""
	switch {
	case e.results != "":
		out, after = []string{"what this one does (" + e.results + ")"}, ", and return its call here"
	case e.fails:
		out, after = append(slices.Clone(out), "an error"), ", and return here when that error is not nil"
	}
	if len(out) > 0 {
		shape = append(shape, "returning "+strings.Join(out, ", "))
	}
	if len(shape) > 0 {
		what += " " + strings.Join(shape, " and ")
	}
	if e.copied != "" {
		if after == "" {
			after = ", and call it here"
		}
		after += " (a pointer's method: the lines change " + e.copied + ", and a method of " + e.recv + " would change a copy)"
	}
	return fmt.Sprintf("move lines %d-%d into %s%s", e.from, e.to, what, after)
}

// extract is the function the statements of block could move into as they
// stand, fn being the function holding them. It is false where moving them
// would not help, or would change what they do: too few statements, or too
// many values shared with the rest of fn; a defer, which would run at the
// new function's end; a break, continue or goto that leaves the block; a
// return other than an error's, unless the block ends fn; a type, constant
// or type parameter only fn sees.
func extract(pass *analysis.Pass, fn ast.Node, block []ast.Stmt, ends bool) (extraction, bool) {
	n := 0
	for _, s := range block {
		n += 1 + nestedStmts(s)
	}
	if n < minExtract || leaves(pass, block, ends) {
		return extraction{}, false
	}
	start, end := block[0].Pos(), block[len(block)-1].End()
	sh := shared{pass: pass, fn: fn, block: block, start: start, end: end, whole: map[*ast.Ident]bool{}}
	ast.Inspect(fn, sh.visit)
	if sh.local || len(sh.in) > maxIn || len(sh.out) > maxOut {
		return extraction{}, false
	}
	line := func(p token.Pos) int { return pass.Fset.Position(p).Line }
	e := extraction{from: line(start), to: line(end), in: sh.in, out: sh.out, recv: sh.recv, copied: sh.copied, fails: fails(pass, block)}
	if ends {
		e.results = sh.resultTypes()
	}
	return e, true
}

// leaves reports whether control leaves block other than past its end or,
// when it ends its function, by a return: see extract.
func leaves(pass *analysis.Pass, block []ast.Stmt, ends bool) bool {
	out := false
	var walk func(n ast.Node, loop, sel bool)
	walk = func(n ast.Node, loop, sel bool) {
		ast.Inspect(n, func(x ast.Node) bool {
			if out || x == nil {
				return false
			}
			switch x := x.(type) {
			case *ast.FuncLit:
				return false
			case *ast.DeferStmt, *ast.LabeledStmt:
				out = true
			case *ast.ReturnStmt:
				out = out || !ends && !returnsError(pass, x)
			case *ast.BranchStmt:
				out = out || x.Label != nil || x.Tok == token.GOTO || x.Tok == token.CONTINUE && !loop || x.Tok == token.BREAK && !loop && !sel
			case *ast.ForStmt:
				if !loop {
					walk(x.Body, true, true)
					return false
				}
			case *ast.RangeStmt:
				if !loop {
					walk(x.Body, true, true)
					return false
				}
			case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if !sel {
					for _, c := range clauses(x) {
						walk(c, loop, true)
					}
					return false
				}
			}
			return !out
		})
	}
	for _, s := range block {
		walk(s, false, false)
	}
	return out
}

// fails reports whether a return of block hands back an error.
func fails(pass *analysis.Pass, block []ast.Stmt) bool {
	return slices.ContainsFunc(block, func(s ast.Stmt) bool {
		found := false
		ast.Inspect(s, func(n ast.Node) bool {
			if _, lit := n.(*ast.FuncLit); lit {
				return false
			}
			r, ok := n.(*ast.ReturnStmt)
			found = found || ok && returnsError(pass, r)
			return !found
		})
		return found
	})
}

// clauses are the case or select clauses of a switch or select statement.
func clauses(s ast.Node) []ast.Stmt {
	switch s := s.(type) {
	case *ast.SwitchStmt:
		return s.Body.List
	case *ast.TypeSwitchStmt:
		return s.Body.List
	case *ast.SelectStmt:
		return s.Body.List
	}
	return nil
}

// returnsError reports whether the last result r returns is an error that is
// not nil: the caller of an extracted function returns it in turn.
func returnsError(pass *analysis.Pass, r *ast.ReturnStmt) bool {
	if len(r.Results) == 0 {
		return false
	}
	last := r.Results[len(r.Results)-1]
	t := pass.TypesInfo.TypeOf(last)
	if id, ok := last.(*ast.Ident); ok && id.Name == "nil" || t == nil {
		return false
	}
	return types.Implements(t, errorIface)
}

// errorType is the type error, and errorIface what it asks of a type.
var (
	errorType  = types.Universe.Lookup("error").Type()
	errorIface = errorType.Underlying().(*types.Interface)
)

// shared collects what the lines of fn from start to end share with the rest
// of it.
type shared struct {
	pass       *analysis.Pass
	fn         ast.Node
	block      []ast.Stmt
	start, end token.Pos
	in, out    []string
	recv       string // the receiver's type, when the lines use it
	copied     string // the receiver's name, when it is a value they change
	local      bool   // the lines name a type or constant only fn sees
	// whole are the variables an assignment in the lines sets whole, as p = q
	// does and p.n = 1 does not; true where it runs whatever the lines do.
	whole map[*ast.Ident]bool
	// around are the loops and function literals the lines sit in.
	around []ast.Node
}

// visit reads n, a node of fn. A variable declared before the lines and read
// in them is an in, with a & when a method or an & takes its address; one
// set in them and read outside them an out. A use of the receiver makes the
// new function a method.
func (s *shared) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
		if n.Pos() < s.start && s.end <= n.End() {
			s.around = append(s.around, n)
		}
	case *ast.FuncDecl:
		if n.Recv != nil && len(n.Recv.List) == 1 && len(n.Recv.List[0].Names) == 1 && s.uses(s.pass.TypesInfo.Defs[n.Recv.List[0].Names[0]]) {
			s.recv = types.ExprString(n.Recv.List[0].Type)
		}
	case *ast.AssignStmt:
		for _, l := range n.Lhs {
			if id, ok := l.(*ast.Ident); ok {
				s.whole[id] = n.Tok == token.ASSIGN && slices.Contains(s.block, ast.Stmt(n))
			}
			s.set(root(l))
		}
	case *ast.IncDecStmt:
		if id, ok := n.X.(*ast.Ident); ok {
			s.whole[id] = false
		}
		s.set(root(n.X))
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			s.take(root(n.X), "&")
		}
	case *ast.SelectorExpr:
		if sel := s.pass.TypesInfo.Selections[n]; sel != nil && sel.Kind() == types.MethodVal && pointerMethod(sel) {
			s.take(root(n.X), "&")
		}
	case *ast.Ident:
		s.take(n, "")
	}
	return true
}

// pointerMethod reports whether sel calls a method of a pointer on a value,
// which takes the value's address.
func pointerMethod(sel *types.Selection) bool {
	recv := sel.Obj().(*types.Func).Signature().Recv()
	if recv == nil || types.IsInterface(sel.Recv()) {
		return false
	}
	_, wants := recv.Type().(*types.Pointer)
	return wants && !carries(sel.Recv()) && !sel.Indirect()
}

// carries reports whether a copy of a value of type t shares what it holds:
// a pointer, a map or a slice.
func carries(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Map, *types.Slice:
		return true
	}
	return false
}

// take notes a use of id in the lines, its address taken when how is "&".
func (s *shared) take(id *ast.Ident, how string) {
	if id == nil || !s.within(id) || s.whole[id] {
		return
	}
	obj := s.pass.TypesInfo.Uses[id]
	if v, ok := obj.(*types.Var); ok && how == "&" {
		s.change(v)
	}
	if obj == nil || !s.inFn(obj) || obj.Pos() >= s.start && obj.Pos() < s.end {
		return
	}
	switch obj := obj.(type) {
	case *types.TypeName, *types.Const:
		s.local = true
	case *types.Var:
		if !obj.IsField() && !s.isRecv(obj) && !slices.Contains(s.in, "&"+id.Name) && !slices.Contains(s.in, id.Name) {
			s.in = append(s.in, how+id.Name)
		}
	}
}

// set notes that the lines set the variable id names, or a part of it, when
// the rest of fn may read it.
func (s *shared) set(id *ast.Ident) {
	if id == nil || id.Name == "_" || !s.within(id) || slices.Contains(s.out, id.Name) {
		return
	}
	v, ok := s.pass.TypesInfo.ObjectOf(id).(*types.Var)
	if !ok || v.IsField() || !s.inFn(v) {
		return
	}
	if s.isRecv(v) {
		_, whole := s.whole[id]
		s.local = s.local || whole && carries(v.Type()) // it would be set in the new function alone
		s.change(v)
		return
	}
	if _, whole := s.whole[id]; carries(v.Type()) && !whole {
		return
	}
	if s.readOutside(v) {
		s.out = append(s.out, id.Name)
	}
}

// change notes that the lines may change v: when it is the receiver, and a
// value, they change fn's own copy of it.
func (s *shared) change(v *types.Var) {
	if s.isRecv(v) && !carries(v.Type()) {
		s.copied = v.Name()
	}
}

// readOutside reports whether code outside the lines may read v once they
// have set it: code after them, a function literal before them, the next
// turn of a loop around them, or the caller, of a named result.
func (s *shared) readOutside(v *types.Var) bool {
	if d, ok := s.fn.(*ast.FuncDecl); ok && d.Type.Results != nil && d.Type.Results.Pos() <= v.Pos() && v.Pos() < d.Type.Results.End() ||
		slices.ContainsFunc(s.around, func(n ast.Node) bool { return v.Pos() < n.Pos() }) {
		return true
	}
	return anyNode(s.fn, func(id *ast.Ident) bool { return id.Pos() >= s.end && s.pass.TypesInfo.Uses[id] == v }) ||
		anyNode(s.fn, func(n *ast.FuncLit) bool {
			return n.End() <= s.start && anyNode(n, func(id *ast.Ident) bool { return s.pass.TypesInfo.Uses[id] == v })
		})
}

// uses reports whether the lines name obj.
func (s *shared) uses(obj types.Object) bool {
	return obj != nil && anyNode(s.fn, func(id *ast.Ident) bool { return s.within(id) && s.pass.TypesInfo.Uses[id] == obj })
}

// within reports whether id sits in the lines.
func (s *shared) within(id *ast.Ident) bool { return s.start <= id.Pos() && id.Pos() < s.end }

// anyNode reports whether ok holds for a node of type N under n.
func anyNode[N ast.Node](n ast.Node, ok func(N) bool) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if x, is := x.(N); is && !found {
			found = ok(x)
		}
		return !found
	})
	return found
}

// inFn reports whether obj is declared inside fn, its parameters included.
func (s *shared) inFn(obj types.Object) bool {
	return s.fn.Pos() <= obj.Pos() && obj.Pos() < s.fn.End()
}

// isRecv reports whether v is fn's receiver.
func (s *shared) isRecv(v *types.Var) bool {
	d, ok := s.fn.(*ast.FuncDecl)
	return ok && d.Recv != nil && d.Recv.Pos() <= v.Pos() && v.Pos() < d.Recv.End()
}

// root is the variable an expression is a part of: x for x.f[i], nil for a
// call's result.
func root(e ast.Expr) *ast.Ident {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return nil
		}
	}
}
