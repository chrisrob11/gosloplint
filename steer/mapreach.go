package steer

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strconv"

	"golang.org/x/tools/go/types/typeutil"
)

// slot is where a value held as an any or a map rests between two
// statements: a variable, parameter or field, a function for what it
// returns, or, for a call through a func value or an interface, a name its
// possible targets share.
type slot any

// mapFlow is where the package's values held as an any or a map[string]any
// go, read off its assignments, arguments, returns and struct literals, and
// the slots whose value some code outside the tests type-asserts to a map.
// It is blind to the order of statements.
type mapFlow struct {
	c     *checker
	to    map[slot][]slot
	reads map[slot]bool
	// shared are the variables that hold a map some other function made.
	shared map[slot]bool
}

// readAsMap reports whether code outside the tests type-asserts what obj returns
// to a map, having received it as an any: a struct would fail that
// assertion, or with a comma-ok go past it in silence. From tuios'
// modernResult, which adds keys to whatever map a handler returns.
//
// What leaves the package is followed one step, by name: a field of an
// exported struct (events.Event{Payload: m} in one package,
// e.Payload.(map[string]any) in another) and a parameter.
func (c *checker) readAsMap(obj types.Object) bool {
	if obj == nil {
		return false
	}
	if c.maps == nil {
		c.maps = newMapFlow(c)
	}
	from := slot(obj)
	if v, ok := obj.(*types.Var); ok {
		if sig, ok := typeUnder(v.Type()).(*types.Signature); ok {
			from, _ = called("", sig)
		}
	}
	return c.maps.flows(from, func(s slot) bool { return c.maps.reads[s] || c.readElsewhere(s) })
}

// flows reports whether from, or a slot its value goes on to, is one that at
// accepts.
func (m *mapFlow) flows(from slot, at func(slot) bool) bool {
	seen := map[slot]bool{from: true}
	for work := []slot{from}; len(work) > 0; work = work[1:] {
		if at(work[0]) {
			return true
		}
		for _, s := range m.to[work[0]] {
			if !seen[s] {
				seen[s] = true
				work = append(work, s)
			}
		}
	}
	return false
}

// nested is the slot of every value put into a map under a key.
const nested = "nested"

// insideMap is what to check before obj's map becomes a struct when the
// package puts that map into another one: code that walks the outer map
// asserts each value on the way, and goes past a struct in silence. From
// tuios' lessons, which look up "data.to.preset" in events built two
// packages away. It names the functions of the module that walk maps.
func (c *checker) insideMap(obj types.Object) string {
	if obj == nil || !c.maps.flows(obj, func(s slot) bool { return s == nested }) {
		return ""
	}
	var walkers []string
	pkgs, _ := c.module()
	for _, p := range pkgs {
		for _, fn := range p.walkers {
			walkers = append(walkers, p.name+"."+fn)
		}
	}
	slices.Sort(walkers)
	const more = 3
	if n := len(walkers) - more; n > 0 {
		walkers = append(walkers[:more], strconv.Itoa(n)+" more")
	}
	where := ""
	if len(walkers) > 0 {
		where = " (here " + list(walkers) + " walk maps key by key)"
	}
	return ". This map goes into another map under a key: if code asserts the values of that one to map[string]any" + where +
		", a struct is passed over in silence, so then keep the map"
}

// elsewhere is parameter i of the function fn, of another package.
type elsewhere struct {
	fn *types.Func
	i  int
}

// readElsewhere reports whether s is an exported field, or a parameter of
// another package's function, that the module asserts to a map, by name.
func (c *checker) readElsewhere(s slot) bool {
	switch s := s.(type) {
	case *types.Var:
		if !s.IsField() || !s.Exported() {
			return false
		}
		pkgs, _ := c.module()
		return slices.ContainsFunc(pkgs, func(p *modPkg) bool { return p.names[asMap+s.Name()] })
	case elsewhere:
		name := s.fn.Name()
		if recv := s.fn.Signature().Recv(); recv != nil {
			if named, ok := types.Unalias(deref(recv.Type())).(*types.Named); ok {
				name = named.Obj().Name() + "." + name
			}
		}
		pkgs, _ := c.module()
		return slices.ContainsFunc(pkgs, func(p *modPkg) bool {
			return p.name == s.fn.Pkg().Name() && p.names[asMap+mapParam(name, s.i)]
		})
	}
	return false
}

func newMapFlow(c *checker) *mapFlow {
	m := &mapFlow{c: c, to: map[slot][]slot{}, reads: map[slot]bool{}, shared: map[slot]bool{}}
	for fn := range c.asValue {
		m.join(fn, "", fn.Signature())
	}
	for _, f := range c.pass.Files {
		if c.testFile(f) {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				m.read(d, nil)
				continue
			}
			fn, ok := c.pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok || fd.Body == nil {
				continue
			}
			if fd.Recv != nil {
				m.join(fn, fn.Name(), fn.Signature())
			}
			m.read(fd.Body, fn)
		}
	}
	return m
}

// join ties the function self to the slots of the calls that may reach it
// without naming it: by a method's name, or by a func value's signature.
func (m *mapFlow) join(self slot, method string, sig *types.Signature) {
	result, arg := called(method, sig)
	m.to[self] = append(m.to[self], result)
	for i := range sig.Params().Len() {
		m.to[arg(i)] = append(m.to[arg(i)], sig.Params().At(i))
	}
}

// called are the slots of a call of some method, or of a func value of sig.
func called(method string, sig *types.Signature) (result string, arg func(i int) slot) {
	name := "." + method
	if method == "" {
		for _, t := range []*types.Tuple{sig.Params(), sig.Results()} {
			name += "("
			for v := range t.Variables() {
				name += types.TypeString(v.Type(), nil) + ","
			}
			name += ")"
		}
	}
	return "result of " + name, func(i int) slot { return fmt.Sprint("argument ", i, " of ", name) }
}

// read adds the flows under n, whose return statements are self's.
func (m *mapFlow) read(n ast.Node, self slot) {
	info := m.c.pass.TypesInfo
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			if sig, ok := info.TypeOf(n).(*types.Signature); ok {
				m.join(n, "", sig)
			}
			m.read(n.Body, n)
			return false
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if len(n.Lhs) == len(n.Rhs) {
					m.assign(n.Rhs[i], l)
				} else if len(n.Rhs) == 1 {
					m.assign(n.Rhs[0], l)
				}
			}
		case *ast.RangeStmt:
			m.overMap(n)
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if len(n.Names) == len(n.Values) {
					m.add(n.Values[i], m.place(name))
				} else if len(n.Values) == 1 {
					m.add(n.Values[0], m.place(name))
				}
			}
		case *ast.ReturnStmt:
			for _, r := range n.Results {
				m.add(r, self)
			}
		case *ast.CompositeLit:
			if st, ok := typeUnder(deref(info.TypeOf(n))).(*types.Struct); ok {
				for i, e := range n.Elts {
					kv, keyed := e.(*ast.KeyValueExpr)
					if keyed {
						e = kv.Value
					}
					if f := structField(st, kv, i); f != nil {
						m.add(e, f)
					}
				}
			} else if stringMapOfAny(info.TypeOf(n)) {
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						m.add(kv.Value, nested)
					}
				}
			}
		case *ast.CallExpr:
			m.arguments(n)
		case *ast.TypeSwitchStmt:
			m.typeSwitch(n)
		case *ast.TypeAssertExpr:
			if n.Type != nil && mapOfAny(info.TypeOf(n.Type)) {
				m.assert(n.X)
			}
		}
		return true
	})
}

// typeSwitch reads a type switch with a case for a map.
func (m *mapFlow) typeSwitch(n *ast.TypeSwitchStmt) {
	info := m.c.pass.TypesInfo
	for _, s := range n.Body.List {
		if !slices.ContainsFunc(s.(*ast.CaseClause).List, func(e ast.Expr) bool { return mapOfAny(info.TypeOf(e)) }) {
			continue
		}
		for x := range ast.Preorder(n.Assign) {
			if ta, ok := x.(*ast.TypeAssertExpr); ok {
				m.assert(ta.X)
			}
		}
	}
}

func (m *mapFlow) assert(e ast.Expr) {
	for _, s := range m.sources(e) {
		m.reads[s] = true
	}
}

// arguments adds each argument of call flowing to its parameter.
func (m *mapFlow) arguments(call *ast.CallExpr) {
	info := m.c.pass.TypesInfo
	sig, ok := typeUnder(info.TypeOf(call.Fun)).(*types.Signature)
	if !ok || isBuiltinCallee(info, call) {
		return
	}
	var arg func(i int) slot
	switch callee := typeutil.Callee(info, call).(type) {
	case *types.Func:
		if recv := callee.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) {
			_, arg = called(callee.Name(), sig)
		} else if callee.Pkg() != m.c.pass.Pkg {
			arg = func(i int) slot { return elsewhere{callee.Origin(), i} }
		} else {
			arg = func(i int) slot { return callee.Origin().Signature().Params().At(i) }
		}
	default:
		_, arg = called("", sig)
	}
	for i, a := range call.Args {
		if sig.Variadic() && i >= sig.Params().Len()-1 {
			break
		}
		m.add(a, arg(i))
	}
}

func isBuiltinCallee(info *types.Info, call *ast.CallExpr) bool {
	_, ok := typeutil.Callee(info, call).(*types.Builtin)
	return ok
}

// add records that e's value comes to rest in to, when e can hold a map.
func (m *mapFlow) add(e ast.Expr, to slot) {
	if to == nil {
		return
	}
	for _, s := range m.sources(e) {
		m.to[s] = append(m.to[s], to)
	}
}

// assign adds e, put into l: a variable, a field, or an element of a map
// that some other function made and may read back.
func (m *mapFlow) assign(e, l ast.Expr) {
	ix, ok := ast.Unparen(l).(*ast.IndexExpr)
	if !ok {
		to := m.place(l)
		if to != nil {
			switch e := ast.Unparen(e).(type) {
			case *ast.CallExpr:
				m.shared[to] = m.shared[to] || len(m.sources(e)) > 0
			case *ast.TypeAssertExpr:
				m.shared[to] = true
			}
		}
		m.add(e, to)
		return
	}
	if stringMapOfAny(m.c.pass.TypesInfo.TypeOf(ix.X)) {
		m.add(e, nested)
	}
	v, ok := m.place(ix.X).(*types.Var)
	if ok && (v.IsField() || v.Kind() == types.ParamVar || m.shared[v]) {
		m.add(e, m.element(ix.Index))
	}
}

// element is the slot of the maps' elements under the constant key, or, for
// any other, under the keys that are not constants.
func (m *mapFlow) element(key ast.Expr) string {
	if v := m.c.pass.TypesInfo.Types[key].Value; v != nil {
		return "element " + v.ExactString()
	}
	return "element"
}

// overMap reads a range over a map: its values are elements, and the map
// itself is one that a struct, which has no range, cannot replace.
func (m *mapFlow) overMap(n *ast.RangeStmt) {
	if !mapOfAny(m.c.pass.TypesInfo.TypeOf(n.X)) {
		return
	}
	if _, isCall := ast.Unparen(n.X).(*ast.CallExpr); isCall && stringMapOfAny(m.c.pass.TypesInfo.TypeOf(n.X)) {
		m.assert(n.X)
	}
	if n.Value != nil {
		if to := m.place(n.Value); to != nil {
			m.to["element"] = append(m.to["element"], to)
		}
	}
}

// place is the variable or field that l, the left side of an assignment,
// names; nil for an element.
func (m *mapFlow) place(l ast.Expr) slot {
	id := identOf(l)
	if id == nil {
		return nil
	}
	v, ok := m.c.pass.TypesInfo.ObjectOf(id).(*types.Var)
	if !ok || !mayHoldMap(v.Type()) {
		return nil
	}
	return v
}

// sources are the slots whose value e is.
func (m *mapFlow) sources(e ast.Expr) []slot {
	info := m.c.pass.TypesInfo
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident, *ast.SelectorExpr:
		if p := m.place(e); p != nil {
			return []slot{p}
		}
	case *ast.IndexExpr:
		if mapOfAny(info.TypeOf(e.X)) {
			return []slot{m.element(e.Index)}
		}
	case *ast.CallExpr:
		if info.Types[e.Fun].IsType() && len(e.Args) == 1 {
			return m.sources(e.Args[0])
		}
		sig, ok := typeUnder(info.TypeOf(e.Fun)).(*types.Signature)
		if !ok || isBuiltinCallee(info, e) {
			return nil
		}
		switch callee := typeutil.Callee(info, e).(type) {
		case *types.Func:
			if recv := callee.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) {
				result, _ := called(callee.Name(), sig)
				return []slot{result}
			}
			return []slot{callee.Origin()}
		default:
			result, _ := called("", sig)
			return []slot{result}
		}
	}
	return nil
}

// mayHoldMap reports whether a value of type t is a map[string]any, or may
// be one.
func mayHoldMap(t types.Type) bool { return emptyInterface(t) || mapOfAny(t) }

// mapOfAny reports whether t is a map of any by string, or a slice of them.
func mapOfAny(t types.Type) bool {
	if s, ok := typeUnder(t).(*types.Slice); ok {
		t = s.Elem()
	}
	return stringMapOfAny(t)
}
