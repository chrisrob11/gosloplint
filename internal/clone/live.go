package clone

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// What code does first with a variable.
const (
	nothing = iota
	reads
	sets // replaces its value, or leaves the function
)

// handover is what a function of a run gives its callers beside a result
// of their own: the variables it returns, and those it takes by pointer.
type handover struct {
	results  []*types.Var // returned: later statements read them
	carried  []*types.Var // passed in and returned: some path leaves them as they were
	pinned   []*types.Var // returned as a pointer: no copy may be used
	shared   []*types.Var // returned, though a literal of the run goes on setting them
	pointers []*types.Var // taken by pointer: the run changes them in place
	declared []*types.Var // declared by the run, and set anew by later statements
}

// change is how a run changes a variable.
type change struct{ whole, inPlace, inLiteral bool }

// handover sorts the variables r sets by what its callers need of them;
// follows is whether code runs after r.
func (r run) handover(follows bool) handover {
	var out handover
	changed := r.changes(r.stmts)
	order := make([]*types.Var, 0, len(changed))
	for v := range changed {
		order = append(order, v)
	}
	for _, v := range r.named(r.stmts) {
		if changed[v] == nil {
			order = append(order, v)
			changed[v] = &change{}
		}
	}
	slices.SortFunc(order, func(a, b *types.Var) int { return cmp.Compare(a.Pos(), b.Pos()) })
	top := map[*types.Var]bool{}
	for _, s := range r.stmts {
		for _, id := range declares(s) {
			if v := r.variable(id); v != nil {
				top[v] = true
			}
		}
	}
	for _, v := range order {
		how, needed := changed[v], r.needed(v, follows)
		switch {
		case v.Name() == "_":
		case r.inside(v) && (!top[v] || !needed):
			if top[v] && follows && r.setAnew(v) {
				out.declared = append(out.declared, v)
			}
		case r.inside(v) && pins(v.Type(), nil):
			out.pinned = append(out.pinned, v)
		case r.inside(v) && r.sharedWithLiteral(v):
			out.shared = append(out.shared, v)
		case r.inside(v):
			out.results = append(out.results, v)
		case pins(v.Type(), nil) || needed && (how.inPlace || how.inLiteral):
			out.pointers = append(out.pointers, v)
		case needed && how.whole && r.first(v) != sets:
			out.carried = append(out.carried, v)
		case needed && how.whole:
			out.results = append(out.results, v)
		}
	}
	return out
}

// first is the first thing r does with v on every path through it.
func (r run) first(v *types.Var) int {
	for _, s := range r.stmts {
		if u := r.use(s, v); u != nothing {
			return u
		}
	}
	return nothing
}

// setAnew reports whether a statement after r names v, which r declares,
// other than to declare it: without r that statement does not compile.
func (r run) setAnew(v *types.Var) bool {
	end, found, declares := r.stmts[len(r.stmts)-1].End(), false, map[*ast.Ident]bool{}
	ast.Inspect(r.body, func(n ast.Node) bool {
		if n == nil || found || n.End() <= end {
			return false
		}
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, e := range n.Lhs {
				if id, ok := e.(*ast.Ident); ok && n.Tok == token.DEFINE && n.Pos() >= end && r.object(id) == v {
					declares[id] = true
				}
			}
		case *ast.Ident:
			found = n.Pos() >= end && r.object(n) == v
			if declares[n] {
				found = false
				end = r.body.End() // declared again from here on
			}
		}
		return !found
	})
	return found
}

// needed reports whether code after r, in its function or in one around it,
// may read v.
func (r run) needed(v *types.Var, follows bool) bool {
	if r.body != r.fd.Body && (v.Pos() < r.ft.Pos() || v.Pos() > r.body.End()) {
		return true // a variable of the function around r's literal
	}
	return follows && r.live(v)
}

// named are the variables of r's function stmts name.
func (r run) named(stmts []ast.Stmt) []*types.Var {
	var out []*types.Var
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if v := r.variable(id); v != nil && !slices.Contains(out, v) {
					out = append(out, v)
				}
			}
			return true
		})
	}
	return out
}

// changes are the variables of r's function that nodes set, and how.
func (r run) changes(nodes []ast.Stmt) map[*types.Var]*change {
	out := map[*types.Var]*change{}
	at := func(v *types.Var) *change {
		if out[v] == nil {
			out[v] = &change{}
		}
		return out[v]
	}
	var walk func(n ast.Node, lit *ast.FuncLit)
	set := func(e ast.Expr, lit *ast.FuncLit) {
		v, part := r.held(e)
		if v == nil {
			return
		}
		at(v).whole = at(v).whole || !part
		at(v).inPlace = at(v).inPlace || part
		at(v).inLiteral = at(v).inLiteral || lit != nil && v.Pos() < lit.Pos()
	}
	walk = func(root ast.Node, lit *ast.FuncLit) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				if n != lit {
					walk(n, n)
					return false
				}
			case *ast.AssignStmt:
				for _, e := range n.Lhs {
					set(e, lit)
				}
			case *ast.IncDecStmt:
				set(n.X, lit)
			case *ast.RangeStmt:
				for _, e := range []ast.Expr{n.Key, n.Value} {
					if e != nil {
						set(e, lit)
					}
				}
			case *ast.UnaryExpr:
				if v, _ := r.held(n.X); n.Op == token.AND && v != nil {
					at(v).inPlace = true
				}
			case *ast.SliceExpr:
				if v, _ := r.held(n.X); v != nil && kind(r.info.TypeOf(n.X)) == "*types.Array" {
					at(v).inPlace = true
				}
			case *ast.SelectorExpr:
				if v := r.byPointer(n); v != nil {
					at(v).inPlace = true
				}
			}
			return true
		})
	}
	for _, n := range nodes {
		walk(n, nil)
	}
	return out
}

// held is the variable whose own memory e names, and whether e is a part of
// it: x.f of a struct x, not of a pointer to one.
func (r run) held(e ast.Expr) (v *types.Var, part bool) {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return r.variable(x), part
		case *ast.SelectorExpr:
			if sel := r.info.Selections[x]; sel == nil || sel.Kind() != types.FieldVal || sel.Indirect() {
				return nil, false
			}
			e, part = x.X, true
		case *ast.IndexExpr:
			t := r.info.TypeOf(x.X)
			if t == nil {
				return nil, false
			}
			if _, ok := t.Underlying().(*types.Array); !ok {
				return nil, false
			}
			e, part = x.X, true
		default:
			return nil, false
		}
	}
}

// byPointer is the variable a method of e = x.m takes the address of: m has
// a pointer receiver, and x is no pointer.
func (r run) byPointer(e *ast.SelectorExpr) *types.Var {
	sel := r.info.Selections[e]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	recv := sel.Obj().(*types.Func).Signature().Recv()
	if _, ok := types.Unalias(recv.Type()).(*types.Pointer); !ok {
		return nil
	}
	t := sel.Recv()
	for _, i := range sel.Index()[:len(sel.Index())-1] {
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			return nil
		}
		t = st.Field(i).Type()
	}
	if _, ok := t.Underlying().(*types.Pointer); ok {
		return nil
	}
	v, _ := r.held(e.X)
	return v
}

// live reports whether a path from the end of r reads v before it is set
// again: later in its blocks, on the next turn of a loop around it, through
// a named result, or in a function literal elsewhere.
func (r run) live(v *types.Var) bool {
	if r.captured(v) {
		return true
	}
	var around []ast.Node
	ast.Inspect(r.body, func(n ast.Node) bool {
		if n == nil || n.Pos() > r.stmts[0].Pos() || n.End() < r.stmts[len(r.stmts)-1].End() {
			return false
		}
		around = append(around, n)
		return true
	})
	last, jumps := r.stmts[len(r.stmts)-1].End(), false
	for _, n := range slices.Backward(around) {
		var list []ast.Stmt
		switch n := n.(type) {
		case *ast.BlockStmt:
			list = n.List
		case *ast.CaseClause, *ast.CommClause:
			list = clauseBody(n.(ast.Stmt))
		case *ast.ForStmt:
			if v.Pos() < n.Body.Pos() && (r.use(n.Post, v) == reads || r.mentions(n.Cond, v) || r.use(n.Body, v) == reads) {
				return true
			}
		case *ast.RangeStmt:
			if v.Pos() < n.Body.Pos() && r.use(n.Body, v) == reads {
				return true
			}
		}
		for _, s := range list {
			if s.Pos() < last {
				continue
			}
			switch r.use(s, v) {
			case reads:
				return true
			case sets:
				if !jumps {
					return false
				}
			}
			alone := r
			alone.stmts = []ast.Stmt{s}
			jumps = jumps || len(alone.jumps()) > 0
		}
		last = max(last, n.End())
	}
	return false
}

// captured reports whether a function literal apart from r names v.
func (r run) captured(v *types.Var) bool {
	found := false
	ast.Inspect(r.body, func(n ast.Node) bool {
		if n == nil || found {
			return false
		}
		lit, ok := n.(*ast.FuncLit)
		found = ok && !r.holds(lit.Pos()) && r.mentions(lit.Body, v)
		return !found
	})
	return found
}

// mentions reports whether n names v.
func (r run) mentions(n ast.Node, v *types.Var) bool {
	return n != nil && slices.ContainsFunc(flat(n), func(x ast.Node) bool {
		id, ok := x.(*ast.Ident)
		return ok && r.object(id) == v
	})
}

// use is the first thing s does with v on the path through it.
func (r run) use(s ast.Stmt, v *types.Var) int {
	list := func(stmts ...ast.Stmt) int {
		for _, s := range stmts {
			if u := r.use(s, v); u != nothing {
				return u
			}
		}
		return nothing
	}
	body := func(b *ast.BlockStmt) int {
		for _, c := range b.List {
			if list(clauseStmts(c)...) == reads {
				return reads
			}
		}
		return nothing
	}
	switch s := s.(type) {
	case nil:
		return nothing
	case *ast.BlockStmt:
		return list(s.List...)
	case *ast.LabeledStmt:
		return r.use(s.Stmt, v)
	case *ast.AssignStmt:
		first := nothing
		for _, e := range s.Rhs {
			if r.mentions(e, v) {
				return reads
			}
		}
		for _, e := range s.Lhs {
			switch {
			case r.variable(e) == v && (s.Tok == token.ASSIGN || s.Tok == token.DEFINE):
				first = sets
			case r.mentions(e, v):
				return reads
			}
		}
		return first
	case *ast.IfStmt:
		if u := r.use(s.Init, v); u != nothing {
			return u
		}
		then, or := r.use(s.Body, v), r.use(s.Else, v)
		switch {
		case r.mentions(s.Cond, v) || then == reads || or == reads:
			return reads
		case then == sets && or == sets:
			return sets
		}
		return nothing
	case *ast.ForStmt:
		if u := r.use(s.Init, v); u != nothing {
			return u
		}
		if r.mentions(s.Cond, v) || r.use(s.Body, v) == reads || r.use(s.Post, v) == reads {
			return reads
		}
		return nothing
	case *ast.RangeStmt:
		if r.mentions(s.X, v) || r.use(s.Body, v) == reads {
			return reads
		}
		return nothing
	case *ast.SwitchStmt:
		if u := r.use(s.Init, v); u != nothing {
			return u
		}
		if r.mentions(s.Tag, v) {
			return reads
		}
		return body(s.Body)
	case *ast.TypeSwitchStmt:
		if u := list(s.Init, s.Assign); u != nothing {
			return u
		}
		return body(s.Body)
	case *ast.SelectStmt:
		return body(s.Body)
	case *ast.ReturnStmt:
		if r.mentions(s, v) || len(s.Results) == 0 && r.isResult(v) {
			return reads
		}
		return sets
	}
	if r.mentions(s, v) {
		return reads
	}
	return nothing
}

// isResult reports whether v is a named result of r's function.
func (r run) isResult(v *types.Var) bool {
	res := r.ft.Results
	return res != nil && res.Pos() <= v.Pos() && v.Pos() < res.End()
}

// sharedWithLiteral reports whether a function literal of r uses v, a
// variable r declares, and it is set in that literal or after r: a copy
// handed to the caller and the literal's would go apart.
func (r run) sharedWithLiteral(v *types.Var) bool {
	used, set := false, false
	for _, s := range r.stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if ok && v.Pos() < lit.Pos() && r.mentions(lit.Body, v) {
				used = true
				set = set || r.changes([]ast.Stmt{lit.Body})[v] != nil
			}
			return true
		})
	}
	return used && (set || r.setAfter(v))
}

// setAfter reports whether a statement after r changes v.
func (r run) setAfter(v *types.Var) bool {
	end, found := r.stmts[len(r.stmts)-1].End(), false
	ast.Inspect(r.body, func(n ast.Node) bool {
		s, ok := n.(ast.Stmt)
		if n == nil || found || n.End() <= end {
			return false
		}
		if ok && n.Pos() >= end {
			found = r.changes([]ast.Stmt{s})[v] != nil
			return false
		}
		return true
	})
	return found
}

// pins reports whether a value of type t must not be copied once used: a
// builder, a buffer, a lock or an atomic, or a struct or array holding one.
func pins(t types.Type, seen []types.Type) bool {
	if slices.Contains(seen, t) {
		return false
	}
	seen = append(seen, t)
	if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil {
		switch name := n.Obj().Pkg().Path() + "." + n.Obj().Name(); {
		case name == "strings.Builder", name == "bytes.Buffer":
			return true
		case strings.HasPrefix(name, "sync.") && name != "sync.Locker", strings.HasPrefix(name, "sync/atomic."):
			return true
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			if pins(f.Type(), seen) {
				return true
			}
		}
	case *types.Array:
		return pins(u.Elem(), seen)
	}
	return false
}
