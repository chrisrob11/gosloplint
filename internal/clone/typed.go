package clone

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

func kindOf(n ast.Node) string { return fmt.Sprintf("%T", n) }

// object is what id names, nil when the type checker did not say.
func (r run) object(id *ast.Ident) types.Object {
	if o := r.info.Defs[id]; o != nil {
		return o
	}
	return r.info.Uses[id]
}

// variable is the variable of r's function, its receiver, parameters and
// results included, that e names.
func (r run) variable(e ast.Expr) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := r.object(id).(*types.Var)
	if !ok || v.IsField() || v.Pos() < r.fd.Pos() || v.Pos() >= r.fd.End() {
		return nil
	}
	return v
}

// inside reports whether v is declared in r's statements.
func (r run) inside(v *types.Var) bool { return r.holds(v.Pos()) }

// holds reports whether pos is in r's statements.
func (r run) holds(pos token.Pos) bool {
	return r.stmts[0].Pos() <= pos && pos < r.stmts[len(r.stmts)-1].End()
}

// calledBy is what call calls and its full name, "" for a conversion, a
// builtin, a value or a name the type checker did not resolve.
func (r run) calledBy(call *ast.CallExpr) (*types.Func, string) {
	fun := ast.Unparen(call.Fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return nil, ""
	}
	fn, ok := r.info.Uses[id].(*types.Func)
	if !ok {
		return nil, ""
	}
	return fn, fn.Origin().FullName()
}

// sameDecls are the positions in q of the names, package qualifiers
// included, that stand for what their counterparts in p do under another
// name: os.DirEntry is fs.DirEntry.
func (c *comparer) sameDecls(p, q []ast.Node) map[token.Pos]bool {
	out := map[token.Pos]bool{}
	for i, n := range q {
		y, ok := n.(*ast.SelectorExpr)
		x, isSel := p[i].(*ast.SelectorExpr)
		if !ok || !isSel {
			continue
		}
		tx, isType := c.a.info.Uses[x.Sel].(*types.TypeName)
		ty, ok := c.b.info.Uses[y.Sel].(*types.TypeName)
		if isType && ok && sameType(tx.Type(), ty.Type()) {
			out[y.X.Pos()], out[y.Sel.Pos()] = true, true
		}
	}
	return out
}

// calls notes each call, of the nodes p and q in step, that calls one
// function in a and another in b, and returns those of b: a func parameter
// stands for the whole call, whatever its arguments are.
func (c *comparer) calls(p, q []ast.Node) []ast.Node {
	var out []ast.Node
	for i, n := range q {
		y, ok := n.(*ast.CallExpr)
		if !ok {
			continue
		}
		x, ok := p[i].(*ast.CallExpr)
		if !ok || slices.ContainsFunc(out, func(n ast.Node) bool { return n.Pos() <= y.Pos() && y.End() <= n.End() }) {
			continue
		}
		there, here := funcName(x.Fun), funcName(y.Fun)
		fx, nx := c.a.calledBy(x)
		fy, ny := c.b.calledBy(y)
		one := nx == ny
		if fx == nil || fy == nil {
			// A value called, a conversion, or code that does not type-check.
			lx, ly := c.la[there], c.lb[here]
			one = there == here || lx && ly || isIdent(x.Fun, there) && isIdent(y.Fun, here) && c.typeName(x.Fun, y.Fun)
		}
		if one {
			continue
		}
		if here == there && fx != nil && fy != nil && c.b.funcs.alike(nx, ny) {
			if !slices.Contains(c.with, here) {
				c.with = append(c.with, here)
			}
			continue
		}
		pl := place{line: c.b.line(y.Pos()), kind: call, here: here, there: there}
		if here == there {
			pl.here, pl.there = owned(fy, here), owned(fx, there)
		}
		if fx != nil && fy != nil {
			pl.generic = !sameType(fx.Signature().Results(), fy.Signature().Results())
		}
		c.note(pl, "call\x00"+nx+there+"\x00"+ny+here)
		out = append(out, y)
	}
	return out
}

// decls are the functions, not methods, of the files read, by full name.
type decls map[string]Span

// owned is name with the type or package f is declared in.
func owned(f *types.Func, name string) string {
	if f == nil || f.Pkg() == nil {
		return name
	}
	if recv := f.Signature().Recv(); recv != nil {
		t := recv.Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		return spell(t, f.Pkg().Path()) + "." + name
	}
	return f.Pkg().Name() + "." + name
}

// alike reports whether functions x and y are one function declared twice:
// spelled alike, and naming nothing of their packages that could differ.
func (d decls) alike(x, y string) bool {
	a, ok := d[x]
	b, isIn := d[y]
	if !ok || !isIn || !slices.EqualFunc(flat(a.fd.Type), flat(b.fd.Type), spelledAlike) || !slices.EqualFunc(flat(a.fd.Body), flat(b.fd.Body), spelledAlike) {
		return false
	}
	return !slices.ContainsFunc(flat(b.fd), func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || id == b.fd.Name {
			return false
		}
		o := b.info.Uses[id]
		return o != nil && o.Pkg() != nil && o.Parent() == o.Pkg().Scope() && o.Pkg().Path() == b.pkg
	})
}

func spelledAlike(p, q ast.Node) bool {
	if id, ok := p.(*ast.Ident); ok {
		other, ok := q.(*ast.Ident)
		return ok && id.Name == other.Name
	}
	lit, ok := p.(*ast.BasicLit)
	return alike(p, q) && (!ok || lit.Value == q.(*ast.BasicLit).Value)
}

// typeName reports whether both x and y name a type: a conversion.
func (c *comparer) typeName(x, y ast.Expr) bool {
	return c.a.info.Types[x].IsType() || c.b.info.Types[y].IsType()
}

// funcName is the last name of a called expression.
func funcName(e ast.Expr) string {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return funcName(e.X)
	case *ast.IndexListExpr:
		return funcName(e.X)
	}
	return ""
}

// typed notes what the nodes p and q, in step, name alike that is not the
// same: values of two types, and the packages' own declarations. calls are
// the nodes of b one func parameter stands for.
func (c *comparer) typed(p, q, calls []ast.Node) {
	up := map[ast.Node]ast.Node{}
	var stack []ast.Node
	for _, n := range q {
		for len(stack) > 0 && (n.Pos() >= stack[len(stack)-1].End() || n.End() > stack[len(stack)-1].End()) {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			up[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
	}
	for i, n := range q {
		in := slices.ContainsFunc(calls, func(call ast.Node) bool { return call.Pos() <= n.Pos() && n.End() <= call.End() })
		switch y := n.(type) {
		case *ast.Ident:
			x, ok := p[i].(*ast.Ident)
			if !ok {
				continue
			}
			vx, vy := c.a.variable(x), c.b.variable(y)
			if vx != nil && vy != nil {
				c.vars[vx] = vy
			}
			if !in {
				c.ident(x, y, vx, vy, up[n])
			}
		case *ast.SelectorExpr:
			if x, ok := p[i].(*ast.SelectorExpr); ok && !in {
				c.selector(x, y, up)
			}
		case *ast.RangeStmt:
			if x, ok := p[i].(*ast.RangeStmt); ok && !in {
				c.core(x.X, y.X)
			}
		case *ast.IndexExpr:
			if x, ok := p[i].(*ast.IndexExpr); ok && !in {
				c.core(x.X, y.X)
			}
		}
	}
}

// ident compares two names: of variables, by type, and of a package's
// declarations, by package.
func (c *comparer) ident(x, y *ast.Ident, vx, vy *types.Var, up ast.Node) {
	if vx != nil && vy != nil || c.twoVars(x, y) {
		tx, ty := c.a.object(x).Type(), c.b.object(y).Type()
		if sameType(tx, ty) {
			return
		}
		c.twoTypes(y, tx, ty)
		if sel, ok := up.(*ast.SelectorExpr); !ok || sel.X != y {
			c.used(y, up)
		}
		return
	}
	ox, oy := c.a.object(x), c.b.object(y)
	if ox == nil || oy == nil || x.Name != y.Name || ox.Pkg() == nil || oy.Pkg() == nil {
		return
	}
	px, py := ox.Pkg().Path(), oy.Pkg().Path()
	pkgX, ok := ox.(*types.PkgName)
	if pkgY, isPkg := oy.(*types.PkgName); ok && isPkg {
		px, py = pkgX.Imported().Path(), pkgY.Imported().Path()
	} else if !topLevel(ox) || !topLevel(oy) {
		if topLevel(ox) && vy != nil && !c.b.inside(vy) || topLevel(oy) && vx != nil && !c.a.inside(vx) {
			c.note(place{line: c.b.line(y.Pos()), kind: value, here: y.Name, there: x.Name}, "decl\x00"+y.Name)
		}
		return
	}
	if px == py {
		return
	}
	kind := value
	switch oy := oy.(type) {
	case *types.Func:
		if slices.Contains(c.with, y.Name) {
			return
		}
		kind = call
	case *types.TypeName:
		if sameType(ox.Type(), oy.Type()) {
			return
		}
		kind, c.whole = typ, true
	case *types.Const:
		if cx, ok := ox.(*types.Const); ok && constant.Compare(cx.Val(), token.EQL, oy.Val()) {
			return
		}
	}
	c.note(place{line: c.b.line(y.Pos()), kind: kind, here: y.Name, there: x.Name}, "decl\x00"+y.Name)
}

// topLevel reports whether o is a declaration of its package: a name one copy
// takes from there and the other from its own parameters is two values.
func topLevel(o types.Object) bool { return o.Parent() == o.Pkg().Scope() }

// twoTypes notes that y, a name or a field of b, is of type ty where its
// counterpart in a is of type tx.
func (c *comparer) twoTypes(y ast.Expr, tx, ty types.Type) {
	tx, ty = apart(tx, ty)
	there, here := spell(tx, c.a.pkg), spell(ty, c.b.pkg)
	key := lastName(there) + "\x00" + lastName(here)
	if here == there {
		there, here = spell(tx, ""), spell(ty, "")
	}
	c.note(place{line: c.b.line(y.Pos()), kind: typ, here: here, there: there, note: "for " + brief(types.ExprString(y))}, key)
}

// selector compares x.f of a with y.f of b, where x and y are of two types:
// a type parameter reads no field, so each field is a value to pass.
func (c *comparer) selector(x, y *ast.SelectorExpr, up map[ast.Node]ast.Node) {
	sx, sy := c.a.info.Selections[x], c.b.info.Selections[y]
	if sx == nil || sy == nil || sx.Kind() != sy.Kind() || sx.Kind() != types.FieldVal && sx.Obj() != sy.Obj() {
		return // calls compares methods
	}
	if sameType(sx.Recv(), sy.Recv()) {
		if sel, ok := up[y].(*ast.SelectorExpr); !sameType(sx.Type(), sy.Type()) && (!ok || sel.X != y) {
			c.twoTypes(y, sx.Type(), sy.Type())
			c.used(y, up[y])
		}
		return
	}
	if c.b.variable(y.X) == nil && !isField(y.X) {
		// The variables and fields of a chain are noted on their own.
		c.twoTypes(y.X, sx.Recv(), sy.Recv())
	}
	parent := up[y]
	if !sameType(sx.Type(), sy.Type()) {
		if sel, ok := parent.(*ast.SelectorExpr); ok && sel.X == y {
			return
		}
		c.twoTypes(y, sx.Type(), sy.Type())
		c.used(y, parent)
	}
	if x.Sel.Name != y.Sel.Name {
		return // leaf notes the two fields
	}
	name := types.ExprString(y)
	if sx.Obj() == sy.Obj() {
		px, _ := embedded(sx)
		py, t := embedded(sy)
		if px == "" && py == "" {
			return // a struct and a pointer to one
		}
		name = types.ExprString(y.X) + py
		switch v := c.b.variable(root(y)); {
		case v == nil || !c.b.inside(v):
			switch t.Underlying().(type) {
			case *types.Interface, *types.Pointer:
			default:
				name = "a pointer to " + name
			}
			if c.deep = true; !slices.Contains(c.common, name) {
				c.common = append(c.common, name)
				if pins(t, nil) {
					c.locks = append(c.locks, name)
				}
			}
			return
		case sx.Kind() == types.MethodVal:
			return // an interface of the method holds the value made here
		}
	}
	// A struct in a third package gives the two no unexported field, and a
	// method has one receiver.
	of := c.b.variable(root(y))
	c.deep = c.deep || c.holder != nil && of != c.holder || !c.a.ownVar(x.X) || !c.b.ownVar(y.X) || c.a.pkg != c.b.pkg && !y.Sel.IsExported()
	c.holder = of
	if as, ok := parent.(*ast.AssignStmt); ok && slices.Contains(as.Lhs, ast.Expr(y)) {
		if !slices.Contains(c.sets, name) {
			c.sets = append(c.sets, name)
		}
		if up[as] == nil {
			c.given[name] = as.End()
		}
		return
	}
	if at, ok := c.given[name]; ok && at <= y.Pos() || slices.Contains(c.reads, name) {
		return // what the run sets on every way there is its own
	}
	c.reads = append(c.reads, name)
	if pins(sy.Type(), nil) {
		c.locks = append(c.locks, name)
	}
	if of != nil && c.b.inside(of) {
		c.inner = append(c.inner, name)
	}
}

// embedded spells the embedded fields sel, a field or method promoted from
// them, goes through, as in ".Status", and is the type it belongs to.
func embedded(sel *types.Selection) (path string, t types.Type) {
	t = sel.Recv()
	for _, i := range sel.Index()[:len(sel.Index())-1] {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		f := t.Underlying().(*types.Struct).Field(i)
		path, t = path+"."+f.Name(), f.Type()
	}
	return path, t
}

// ownVar reports whether e is a variable of a type r's package declares.
func (r run) ownVar(e ast.Expr) bool {
	v := r.variable(e)
	if v == nil || r.inside(v) {
		return false
	}
	n, ok := apartNamed(v.Type())
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == r.pkg
}

func isField(e ast.Expr) bool {
	_, ok := ast.Unparen(e).(*ast.SelectorExpr)
	return ok
}

// used records that y, of two types, is used as a whole, compared with nil
// or otherwise.
func (c *comparer) used(y ast.Expr, up ast.Node) {
	if b, ok := up.(*ast.BinaryExpr); !ok || b.X != y || !isIdent(b.Y, "nil") {
		c.whole = true
	} else if c.nilTest == "" {
		c.nilTest = types.ExprString(y)
		_, c.nilPointer = c.b.info.TypeOf(y).Underlying().(*types.Pointer)
	}
}

// core notes a range or an index over values of two kinds, a slice and a
// map: no type parameter is both.
func (c *comparer) core(x, y ast.Expr) {
	tx, ty := c.a.info.TypeOf(x), c.b.info.TypeOf(y)
	if tx == nil || ty == nil {
		return
	}
	if kx, ky := kind(tx), kind(ty); kx != ky {
		c.places = append(c.places, place{line: c.b.line(y.Pos()), kind: other})
	}
}

func kind(t types.Type) string {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	return fmt.Sprintf("%T", t.Underlying())
}

// sameType reports whether a and b, of packages loaded apart, are one type.
func sameType(a, b types.Type) bool {
	if types.Identical(a, b) || a == types.Typ[types.Invalid] || b == types.Typ[types.Invalid] {
		return true
	}
	full := func(p *types.Package) string { return p.Path() }
	if types.TypeString(a, full) != types.TypeString(b, full) {
		return false
	}
	// Two types declared in two functions are spelled alike.
	na, ok := apartNamed(a)
	nb, isNamed := apartNamed(b)
	return !ok || !isNamed || na.Obj().Parent() == nil || na.Obj().Pkg() == nil || na.Obj().Parent() == na.Obj().Pkg().Scope() ||
		types.TypeString(na.Underlying(), full) == types.TypeString(nb.Underlying(), full)
}

// apartNamed is the named type t is, or points to.
func apartNamed(t types.Type) (*types.Named, bool) {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return n, ok
}

// apart strips from a and b the pointers, slices and maps both are.
func apart(a, b types.Type) (types.Type, types.Type) {
	for {
		a, b = types.Unalias(a), types.Unalias(b)
		type elem interface{ Elem() types.Type }
		x, ok := a.(elem)
		y, isElem := b.(elem)
		if !ok || !isElem || fmt.Sprintf("%T", a) != fmt.Sprintf("%T", b) {
			return a, b
		}
		if mx, ok := a.(*types.Map); ok && !sameType(mx.Key(), b.(*types.Map).Key()) {
			return a, b
		}
		a, b = x.Elem(), y.Elem()
	}
}

// spell is t as code in package pkg names it.
func spell(t types.Type, pkg string) string {
	if _, ok := t.(*types.Struct); ok {
		return "struct"
	}
	return types.TypeString(t, func(p *types.Package) string {
		if p.Path() == pkg {
			return ""
		}
		return p.Name()
	})
}

// lastName is the name of a type without its package.
func lastName(s string) string { return s[strings.LastIndexByte(s, '.')+1:] }
