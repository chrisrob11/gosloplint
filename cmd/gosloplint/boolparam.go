package main

import (
	"fmt"
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// boolDecl is one func of the module with two or more bool parameters,
// and the calls of it from every build of the module, its tests' among
// them, matched by name since each build type-checks it anew.
type boolDecl struct {
	unit     fileUnit
	decl     *ast.FuncDecl
	fn       *types.Func
	bools    int
	calls    int
	literals int // calls passing two or more true/false literals
}

// boolParams is the boolparam findings of units, every file of the
// module: a func with two or more bool parameters that is exported, or
// that some call passes two or more true/false literals, reported once at
// its declaration when its package is one want holds (all when nil).
func boolParams(pkgs []*packages.Package, units []fileUnit, want map[string]bool) []expFinding {
	ifaces := moduleInterfaces(pkgs)
	decls := map[symbol]*boolDecl{}
	var order []symbol
	for _, u := range units {
		if u.test {
			continue
		}
		for _, d := range u.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			fn, ok := u.pkg.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok || implementsMethod(fn, ifaces) {
				continue
			}
			if n := boolCount(fn.Signature()); n >= 2 {
				s, _ := hookSymbol(fn)
				decls[s] = &boolDecl{unit: u, decl: fd, fn: fn, bools: n}
				order = append(order, s)
			}
		}
	}
	for _, u := range units {
		info := u.pkg.TypesInfo
		ast.Inspect(u.file, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, _ := calleeOf(info, c.Fun)
			if fn == nil {
				return true
			}
			s, ok := hookSymbol(fn.Origin())
			d := decls[s]
			if !ok || d == nil {
				return true
			}
			d.calls++
			if boolLiterals(info, c) >= 2 {
				d.literals++
			}
			return true
		})
	}
	var out []expFinding
	for _, s := range order {
		d := decls[s]
		fn := d.fn
		if want != nil && !want[d.unit.path] || d.literals == 0 && !fn.Exported() {
			continue
		}
		msg := fmt.Sprintf("%s takes %d bool parameters; %d of its %d calls pass two or more true/false literals: name the choices with a typed constant or an options struct",
			fn.Name(), d.bools, d.literals, d.calls)
		if f, ok := d.unit.finding(boolparamName, d.decl.Name.Pos(), msg); ok {
			out = append(out, f)
		}
	}
	return out
}

// boolCount is how many parameters of sig are of type bool itself, not a
// named type over it.
func boolCount(sig *types.Signature) int {
	n := 0
	for i := range sig.Params().Len() {
		if types.Identical(sig.Params().At(i).Type(), types.Typ[types.Bool]) {
			n++
		}
	}
	return n
}

// boolLiterals is how many arguments of c are the literal true or false.
func boolLiterals(info *types.Info, c *ast.CallExpr) int {
	n := 0
	for _, a := range c.Args {
		id := ident(a)
		if id == nil {
			continue
		}
		if obj := info.Uses[id]; obj != nil && (obj == types.Universe.Lookup("true") || obj == types.Universe.Lookup("false")) {
			n++
		}
	}
	return n
}

// moduleIface is one interface with methods: generic when it is a generic
// type's or a type parameter's constraint, whose methods types.Implements
// cannot match against a concrete type.
type moduleIface struct {
	iface   *types.Interface
	generic bool
}

// moduleInterfaces is every interface with methods that pkgs declare,
// import or write inline, the constraints of their type parameters among
// them.
func moduleInterfaces(pkgs []*packages.Package) []moduleIface {
	seen := map[*types.Interface]bool{}
	var out []moduleIface
	add := func(t types.Type, generic bool) {
		it, ok := t.Underlying().(*types.Interface)
		if !ok || it.NumMethods() == 0 || seen[it] {
			return
		}
		seen[it] = true
		out = append(out, moduleIface{it, generic || !it.IsMethodSet()})
	}
	visited := map[*types.Package]bool{}
	var visit func(*types.Package)
	visit = func(tp *types.Package) {
		if visited[tp] {
			return
		}
		visited[tp] = true
		for _, name := range tp.Scope().Names() {
			if tn, ok := tp.Scope().Lookup(name).(*types.TypeName); ok && !tn.IsAlias() {
				n, isNamed := tn.Type().(*types.Named)
				add(tn.Type(), isNamed && n.TypeParams().Len() > 0)
			}
		}
		for _, imp := range tp.Imports() {
			visit(imp)
		}
	}
	add(types.Universe.Lookup("error").Type(), false)
	for _, p := range pkgs {
		if p.Types != nil {
			visit(p.Types)
		}
		if p.TypesInfo == nil {
			continue
		}
		for _, obj := range p.TypesInfo.Defs {
			if tn, ok := obj.(*types.TypeName); ok {
				if tp, ok := tn.Type().(*types.TypeParam); ok {
					add(tp.Constraint(), true)
				} else if !tn.IsAlias() {
					n, isNamed := tn.Type().(*types.Named)
					add(tn.Type(), isNamed && n.TypeParams().Len() > 0)
				}
			}
		}
		for _, tv := range p.TypesInfo.Types {
			if tv.Type != nil {
				add(tv.Type, false)
			}
		}
	}
	return out
}

// implementsMethod reports whether fn is a method its receiver may need
// to satisfy an interface of ifaces: one with a method of fn's name that
// the receiver implements, or, for a generic interface, one whose every
// method the receiver has by name. A generic receiver is assumed to.
func implementsMethod(fn *types.Func, ifaces []moduleIface) bool {
	recv := fn.Signature().Recv()
	if recv == nil {
		return false
	}
	tn := typeNameOf(recv.Type())
	if tn == nil {
		return false
	}
	n, ok := tn.Type().(*types.Named)
	if !ok || n.TypeParams().Len() > 0 {
		return true
	}
	ptr := types.NewPointer(n)
	for _, mi := range ifaces {
		if !hasMethod(mi.iface, fn.Name()) {
			continue
		}
		if types.Implements(ptr, mi.iface) || mi.generic && hasMethodNames(ptr, mi.iface) {
			return true
		}
	}
	return false
}

// hasMethodNames reports whether t has a method of each name it has.
func hasMethodNames(t types.Type, it *types.Interface) bool {
	for i := range it.NumMethods() {
		m := it.Method(i)
		if obj, _, _ := types.LookupFieldOrMethod(t, true, m.Pkg(), m.Name()); obj == nil {
			return false
		}
	}
	return true
}
