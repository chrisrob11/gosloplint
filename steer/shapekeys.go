package steer

import (
	"go/ast"
	"go/constant"
	"go/types"
	"slices"

	"golang.org/x/tools/go/cfg"
	"golang.org/x/tools/go/types/typeutil"
)

// keysAt is the constant keys of the map v that every path to use, an
// identifier naming v in the body, has set: those a later return, after one
// that hands v back without them, adds are not among them.
func (f funcBody) keysAt(v *types.Var, use *ast.Ident) []string {
	info := f.c.pass.TypesInfo
	g := f.c.flowGraph(f.body)
	in := make([][]string, len(g.Blocks))
	reached := make([]bool, len(g.Blocks))
	through := func(b *cfg.Block, keys []string) (out []string, found bool) {
		for _, n := range b.Nodes {
			if inside(n, use.Pos()) {
				return keys, true
			}
			keys = keysAfter(info, n, v, keys)
		}
		return keys, false
	}
	reached[0] = true
	for work := []*cfg.Block{g.Blocks[0]}; len(work) > 0; {
		b := work[0]
		work = work[1:]
		out, _ := through(b, in[b.Index])
		for _, s := range b.Succs {
			next := out
			if reached[s.Index] {
				next = slices.DeleteFunc(slices.Clone(in[s.Index]), func(k string) bool { return !slices.Contains(out, k) })
				if len(next) == len(in[s.Index]) {
					continue
				}
			}
			in[s.Index], reached[s.Index] = next, true
			work = append(work, s)
		}
	}
	for _, b := range g.Blocks {
		if keys, found := through(b, in[b.Index]); found {
			return keys
		}
	}
	return nil
}

// flowGraph is body's control flow graph, built once.
func (c *checker) flowGraph(body *ast.BlockStmt) *cfg.CFG {
	if c.graphs == nil {
		c.graphs = map[*ast.BlockStmt]*cfg.CFG{}
	}
	g := c.graphs[body]
	if g == nil {
		g = cfg.New(body, func(call *ast.CallExpr) bool { return !isBuiltinCall(c.pass.TypesInfo, call, "panic") })
		c.graphs[body] = g
	}
	return g
}

// keysAfter is the keys set in v after n runs, given those set before it.
// What a func literal sets is set only if it is called, so does not count.
func keysAfter(info *types.Info, n ast.Node, v *types.Var, keys []string) []string {
	is := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && info.ObjectOf(id) == v
	}
	set := func(l, r ast.Expr) {
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok && is(ix.X) {
			if k, ok := constantKey(info, ix.Index); ok {
				keys = append(slices.Clip(keys), k)
			}
			return
		}
		if !is(l) {
			return
		}
		keys = nil
		if lit, ok := ast.Unparen(r).(*ast.CompositeLit); ok {
			for _, e := range lit.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if k, ok := constantKey(info, kv.Key); ok {
						keys = append(keys, k)
					}
				}
			}
		}
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					set(l, n.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			if len(n.Names) == len(n.Values) {
				for i, l := range n.Names {
					set(l, n.Values[i])
				}
			}
		}
		return true
	})
	return unique(keys)
}

// constantKey is e's constant string value.
func constantKey(info *types.Info, e ast.Expr) (string, bool) {
	tv := info.Types[e]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// join is the one shape of several maps: every key of each, and in maybe
// each key some of them lacks or has on some paths only.
func join(vals []anyValue) anyValue {
	all := anyValue{origin: shaped}
	for _, v := range vals {
		all.funcs, all.schema = all.funcs || v.funcs, all.schema || v.schema
		all.nulls = append(all.nulls, v.nulls...)
		all.maybe = append(all.maybe, v.maybe...)
		all.keys = append(all.keys, v.keys...)
		all.from = append(all.from, v.from...)
		if all.kind == "" {
			all.kind = v.kind
		}
	}
	for _, k := range all.keys {
		if slices.ContainsFunc(vals, func(v anyValue) bool { return !slices.Contains(v.keys, k) }) {
			all.maybe = append(all.maybe, k)
		}
	}
	all.keys, all.maybe, all.nulls, all.from = unique(all.keys), unique(all.maybe), unique(all.nulls), unique(all.from)
	return all
}

// shapeOf joins what rc's function returns at pos, reading a call it returns
// whole through to the keys its callee sets. ok is false when some return
// hands back a map steer cannot read the keys of: a struct with the keys it
// can read would lose the others.
func (c *checker) shapeOf(rc resultCtx, pos int) (v anyValue, ok bool) {
	return c.shapeThrough(funcBody{c, rc.ft, rc.body}, pos, rc.n, map[*types.Func]bool{rc.fn: true})
}

func (c *checker) shapeThrough(f funcBody, pos, n int, seen map[*types.Func]bool) (anyValue, bool) {
	vals, _, known := f.returns(pos, n)
	if !known {
		return anyValue{}, false
	}
	var shapes []anyValue
	for _, v := range vals {
		if v.origin == passed {
			if c.empty(v.expr) {
				if mapLike(c.pass.TypesInfo.TypeOf(v.expr)) {
					shapes = append(shapes, anyValue{origin: shaped}) // no key at all
				}
				continue
			}
			call, ok := v.expr.(*ast.CallExpr)
			if !ok {
				return anyValue{}, false
			}
			fn, _ := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
			d := c.declOf(fn)
			if d == nil || d.Body == nil || c.asValue[fn.Origin()] || c.dictated(d) {
				return anyValue{}, false
			}
			if seen[fn.Origin()] {
				continue
			}
			seen[fn.Origin()] = true
			through, ok := c.shapeThrough(funcBody{c, d.Type, d.Body}, v.at, fn.Signature().Results().Len(), seen)
			if !ok {
				return anyValue{}, false
			}
			v = through
			v.from = append(v.from, funcName(d))
		}
		if v.origin != shaped {
			return anyValue{}, false
		}
		shapes = append(shapes, v)
	}
	return join(shapes), len(shapes) > 0
}

// empty reports whether e makes a map or slice with nothing in it.
func (c *checker) empty(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	call, isCall := e.(*ast.CallExpr)
	return ok && len(lit.Elts) == 0 || isCall && isBuiltinCall(c.pass.TypesInfo, call, "make")
}

func mapLike(t types.Type) bool {
	_, ok := typeUnder(t).(*types.Map)
	return ok
}
