package main

import (
	"cmp"
	"flag"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/ignore"
)

// The checks of `gosloplint exp cohesion`, named exp:<check> by the ignore
// directive and the baseline.
const (
	cohesionName    = "cohesion"
	passthroughName = "passthrough"
	layerName       = "layer"
)

const cohesionUsage = `usage: gosloplint exp cohesion [flags] [packages]

Experimental: output and flags may change between minor versions.

Reports, in the packages named (default: every package of the module
holding the working directory):

  cohesion     a type whose methods fall into groups that share no field and
               never call each other (LCOM4 of 2 or more), at least two of
               them of -group-min methods: several types under one name. A
               method touching nothing of its receiver is left out, and so
               is a group of one-statement accessors of one field.
  passthrough  a func or method whose body only passes its parameters,
               unchanged, to another function and returns its results. A
               method is not one when it implements an interface its type
               satisfies and forwards to another type: an adapter.
  layer        a package whose exported funcs are more than -layer-share
               pass-throughs, with at least -layer-min exported funcs.

Generated and test files are skipped. It exits 1 on findings, 0 when clean
and 2 on an error. Flags:
`

// cohesionConfig is when exp cohesion reports a layer.
type cohesionConfig struct {
	layerShare float64
	layerMin   int
	groupMin   int
}

// cohesionCheck binds the flags of exp cohesion to fs, each prefixed with
// prefix, and returns its check.
func cohesionCheck(fs *flag.FlagSet, prefix string) expCheck {
	cfg := &cohesionConfig{}
	fs.Float64Var(&cfg.layerShare, prefix+"layer-share", 0.5, "report a package whose exported funcs are more than this share pass-throughs")
	fs.IntVar(&cfg.layerMin, prefix+"layer-min", 4, "report a layer only with at least this many exported funcs")
	fs.IntVar(&cfg.groupMin, prefix+"group-min", 2, "report a type only when at least two of its method groups have this many methods")
	return func(pkgs []*packages.Package, want map[string]bool) []expFinding {
		return cohesion(pkgs, *cfg, want)
	}
}

// runCohesion is `gosloplint exp cohesion`.
func runCohesion(args []string, stdout, stderr io.Writer) int {
	return runFindings(cohesionName, cohesionUsage, args, stdout, stderr, false, func(fs *flag.FlagSet) expCheck {
		return cohesionCheck(fs, "")
	})
}

// cohesion is the cohesion, pass-through and layer findings of pkgs in the
// packages want holds (all when nil).
func cohesion(pkgs []*packages.Package, cfg cohesionConfig, want map[string]bool) []expFinding {
	base := map[string]*packages.Package{}
	for _, p := range basePackages(pkgs, nil) {
		base[p.PkgPath] = p
	}
	ifaces := interfacesByMethod(base)
	var out []expFinding
	for _, p := range basePackages(pkgs, want) {
		dirs := directives(p)
		out = append(out, lowCohesion(p, dirs, cfg.groupMin)...)
		found, _, _ := passThroughs(p, dirs, cfg, ifaces)
		out = append(out, found...)
	}
	return out
}

// lowCohesion is the cohesion findings of p: each type with two or more
// method groups of at least groupMin methods. A one-method group is most
// often a record's derived value, such as a key or a flag test, not a
// second type.
func lowCohesion(p *packages.Package, dirs map[string][]*ignore.Directive, groupMin int) []expFinding {
	byType := map[*types.TypeName][]*ast.FuncDecl{}
	for _, f := range sourceFiles(p) {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Body != nil {
				if tn := receiverType(p.TypesInfo, fd); tn != nil {
					byType[tn] = append(byType[tn], fd)
				}
			}
		}
	}
	var out []expFinding
	generated := map[string]bool{}
	for _, f := range p.Syntax {
		generated[p.Fset.Position(f.Pos()).Filename] = ast.IsGenerated(f)
	}
	for tn, decls := range byType {
		pos := p.Fset.Position(tn.Pos())
		if generated[pos.Filename] {
			continue
		}
		groups := methodGroups(p.TypesInfo, tn, decls)
		big := 0
		for _, g := range groups {
			if len(g) >= groupMin {
				big++
			}
		}
		if big < 2 || ignored(p.Fset, dirs[pos.Filename], cohesionName, tn.Pos()) {
			continue
		}
		parts := make([]string, len(groups))
		for i, g := range groups {
			parts[i] = "{" + strings.Join(g, ", ") + "}"
		}
		out = append(out, expFinding{pkg: p.PkgPath, check: cohesionName, pos: pos,
			msg: fmt.Sprintf("type %s has %d method groups that share no field and never call each other (LCOM4 %d): %s: split it into types", tn.Name(), len(groups), len(groups), strings.Join(parts, " "))})
	}
	return out
}

// receiverType is the type fd is a method of, its generic origin for a
// generic type.
func receiverType(info *types.Info, fd *ast.FuncDecl) *types.TypeName {
	fn, ok := info.Defs[fd.Name].(*types.Func)
	if !ok {
		return nil
	}
	return typeNameOf(fn.Signature().Recv().Type())
}

// typeNameOf is the declared type t is, or points to, its generic origin
// for an instance; nil for an unnamed type.
func typeNameOf(t types.Type) *types.TypeName {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Origin().Obj()
	}
	return nil
}

// methodGroups is the names of the methods of tn, declared by decls, in
// the connected components of LCOM4: two methods connect when they touch a
// common field or one calls the other. A method using the receiver whole
// touches every field, and one touching nothing of tn is in no group. A
// group of accessors alone, one-statement methods touching one field, is
// left out: a getter says nothing of the type's cohesion. Groups are
// ordered by their first method.
func methodGroups(info *types.Info, tn *types.TypeName, decls []*ast.FuncDecl) [][]string {
	slices.SortFunc(decls, func(a, b *ast.FuncDecl) int { return cmp.Compare(a.Pos(), b.Pos()) })
	nfields := 1
	if st, ok := tn.Type().Underlying().(*types.Struct); ok && st.NumFields() > 0 {
		nfields = st.NumFields()
	}
	n := len(decls)
	parent := make([]int, n+nfields)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	union := func(a, b int) { parent[find(a)] = find(b) }
	index := map[*types.Func]int{}
	for i, fd := range decls {
		if fn, ok := info.Defs[fd.Name].(*types.Func); ok {
			index[fn] = i
		}
	}
	node, accessor, touched := make([]bool, n), make([]bool, n), make([]bool, nfields)
	for i, fd := range decls {
		use := receiverUse(info, tn, fd)
		node[i] = node[i] || len(use.fields)+len(use.calls) > 0 || use.whole
		accessor[i] = isAccessor(fd, use)
		for _, f := range use.fields {
			union(i, n+f)
			touched[f] = true
		}
		if use.whole {
			for f := range nfields {
				union(i, n+f)
				touched[f] = true
			}
		}
		for _, c := range use.calls {
			if j, ok := index[c]; ok {
				node[j] = true
				union(i, j)
			}
		}
	}
	var groups [][]string
	fielded, substantive := map[int]bool{}, map[int]bool{}
	for f, ok := range touched {
		if ok {
			fielded[find(n+f)] = true
		}
	}
	for i := range decls {
		if node[i] && !accessor[i] && fielded[find(i)] {
			substantive[find(i)] = true
		}
	}
	at := map[int]int{}
	for i, fd := range decls {
		root := find(i)
		if !node[i] || !substantive[root] {
			continue
		}
		g, ok := at[root]
		if !ok {
			g = len(groups)
			at[root] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], fd.Name.Name)
	}
	return groups
}

// methodUse is what a method's body uses of its receiver's type: fields,
// by index in the struct (an embedded one for a promoted method), the
// type's own methods it calls, and whole when it uses the receiver as a
// value rather than through a selector.
type methodUse struct {
	fields []int
	calls  []*types.Func
	whole  bool
}

// receiverUse is what fd, a method of tn, uses of tn. A selector on any
// value of tn counts, not only the receiver's.
func receiverUse(info *types.Info, tn *types.TypeName, fd *ast.FuncDecl) methodUse {
	var recv types.Object
	if names := fd.Recv.List[0].Names; len(names) == 1 {
		recv = info.Defs[names[0]]
	}
	var use methodUse
	selected := map[*ast.Ident]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		sel := info.Selections[se]
		if sel == nil || typeNameOf(sel.Recv()) != tn {
			return true
		}
		if id, ok := ast.Unparen(se.X).(*ast.Ident); ok {
			selected[id] = true
		}
		switch {
		case sel.Kind() == types.FieldVal || len(sel.Index()) > 1:
			use.fields = append(use.fields, sel.Index()[0])
		default:
			if fn, ok := sel.Obj().(*types.Func); ok {
				use.calls = append(use.calls, fn.Origin())
			}
		}
		return true
	})
	if recv != nil {
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && info.Uses[id] == recv && !selected[id] {
				use.whole = true
			}
			return !use.whole
		})
	}
	return use
}

// isAccessor reports whether fd, using use of its receiver's type, is
// one statement touching one field and calling none of the type's
// methods: a getter or setter, even one copying or converting the field.
func isAccessor(fd *ast.FuncDecl, use methodUse) bool {
	return len(fd.Body.List) == 1 && !use.whole && len(use.calls) == 0 && len(slices.Compact(slices.Sorted(slices.Values(use.fields)))) == 1
}

// passThroughs is the pass-through and layer findings of p, with how many
// exported funcs and methods p has and how many of them are pass-throughs.
func passThroughs(p *packages.Package, dirs map[string][]*ignore.Directive, cfg cohesionConfig, ifaces map[string][]foreignInterface) (found []expFinding, exported, forwarding int) {
	var out []expFinding
	var clause *ast.File
	for _, f := range sourceFiles(p) {
		if clause == nil || clause.Doc == nil && f.Doc != nil {
			clause = f
		}
		shim := constrained(f)
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			public := fd.Name.IsExported() && (fd.Recv == nil || receiverType(p.TypesInfo, fd) != nil && receiverType(p.TypesInfo, fd).Exported())
			if public {
				exported++
			}
			callee := passThrough(p.TypesInfo, fd)
			if callee == nil || shim || isAdapter(p.TypesInfo, fd, callee, ifaces) {
				continue
			}
			if public {
				forwarding++
			}
			pos := p.Fset.Position(fd.Name.Pos())
			if ignored(p.Fset, dirs[pos.Filename], passthroughName, fd.Name.Pos()) {
				continue
			}
			kind := "func"
			if fd.Recv != nil {
				kind = "method"
			}
			out = append(out, expFinding{pkg: p.PkgPath, check: passthroughName, pos: pos,
				msg: fmt.Sprintf("%s %s only passes its parameters to %s and returns its results: call %s directly", kind, fd.Name.Name, calleeName(p.Types, callee), calleeName(p.Types, callee))})
		}
	}
	if clause == nil || exported < cfg.layerMin || float64(forwarding) <= cfg.layerShare*float64(exported) {
		return out, exported, forwarding
	}
	pos := p.Fset.Position(clause.Name.Pos())
	if !ignored(p.Fset, dirs[pos.Filename], layerName, clause.Name.Pos()) {
		out = append(out, expFinding{pkg: p.PkgPath, check: layerName, pos: pos,
			msg: fmt.Sprintf("package %s: %d of its %d exported funcs (%d%%) only pass their parameters to another function: a layer that adds nothing; call the targets directly, or give the layer a job",
				p.Name, forwarding, exported, forwarding*100/exported)})
	}
	return out, exported, forwarding
}

// constrained reports whether f has a //go:build line: a func there
// forwarding to a platform's own is a shim its twins on other platforms
// match.
func constrained(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() >= f.Package {
			break
		}
		for _, c := range g.List {
			if strings.HasPrefix(c.Text, "//go:build ") {
				return true
			}
		}
	}
	return false
}

// calleeName is fn as code in pkg spells it: Name, pkg.Name, or T.Name
// for a method.
func calleeName(pkg *types.Package, fn *types.Func) string {
	if recv := fn.Signature().Recv(); recv != nil {
		if tn := typeNameOf(recv.Type()); tn != nil {
			return tn.Name() + "." + fn.Name()
		}
		return fn.Name()
	}
	if fn.Pkg() != nil && fn.Pkg() != pkg {
		return fn.Pkg().Name() + "." + fn.Name()
	}
	return fn.Name()
}

// passThrough is the function fd's body forwards to, nil when it does not
// forward. It forwards when its body is one call, returned when fd has
// results and with none to drop when it has none, whose callee is a
// declared func or method reached by a selector chain and whose arguments
// are fd's parameters, each passed once and unchanged, in any order; the
// receiver may be the chain's root. A method passing its receiver on is
// not one: it gives a func a method form, or dispatches on a parameter.
func passThrough(info *types.Info, fd *ast.FuncDecl) *types.Func {
	if len(fd.Body.List) != 1 {
		return nil
	}
	var call *ast.CallExpr
	switch s := fd.Body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(s.Results) == 1 {
			call, _ = ast.Unparen(s.Results[0]).(*ast.CallExpr)
		}
	case *ast.ExprStmt:
		call, _ = s.X.(*ast.CallExpr)
		if t, ok := info.TypeOf(call).(*types.Tuple); call != nil && (!ok || t.Len() > 0) {
			return nil
		}
	}
	if call == nil {
		return nil
	}
	params := map[types.Object]int{}
	for _, field := range fd.Type.Params.List {
		if len(field.Names) == 0 {
			return nil
		}
		for _, name := range field.Names {
			if name.Name == "_" {
				return nil
			}
			params[info.Defs[name]] = 0
		}
	}
	var recv types.Object
	if fd.Recv != nil && len(fd.Recv.List[0].Names) == 1 {
		recv = info.Defs[fd.Recv.List[0].Names[0]]
	}
	callee, root := calleeOf(info, call.Fun)
	if callee == nil || callee == info.Defs[fd.Name] || hidden(fd, callee) || held(info, call.Fun, params, recv) {
		return nil
	}
	if root != nil {
		if obj := info.Uses[root]; obj != nil {
			if _, ok := params[obj]; ok {
				params[obj]++
			}
		}
	}
	for _, a := range call.Args {
		id, ok := ast.Unparen(a).(*ast.Ident)
		if !ok {
			return nil
		}
		obj := info.Uses[id]
		if _, ok := params[obj]; ok {
			params[obj]++
			continue
		}
		return nil
	}
	for _, n := range params {
		if n != 1 {
			return nil
		}
	}
	return callee
}

// calleeOf is the declared func or method fun names, through a chain of
// selectors from root, an identifier; nil when fun is anything else, such
// as a call, an index, a func value, a conversion or a builtin.
func calleeOf(info *types.Info, fun ast.Expr) (*types.Func, *ast.Ident) {
	fun = ast.Unparen(fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var name *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		name = f
	case *ast.SelectorExpr:
		name = f.Sel
	default:
		return nil, nil
	}
	fn, ok := info.Uses[name].(*types.Func)
	if !ok {
		return nil, nil
	}
	for {
		switch f := fun.(type) {
		case *ast.Ident:
			return fn, f
		case *ast.SelectorExpr:
			fun = ast.Unparen(f.X)
		default:
			return nil, nil
		}
	}
}

// hidden reports whether fd is exported and callee is not, the export
// being how callers outside the package reach it, or callee is in the
// standard library, the export naming a job its callers need not know is
// done by that func.
func hidden(fd *ast.FuncDecl, callee *types.Func) bool {
	return fd.Name.IsExported() && (!callee.Exported() || standard(callee.Pkg()))
}

// standard reports whether pkg is in the standard library: its path's
// first element has no dot.
func standard(pkg *types.Package) bool {
	return pkg != nil && !strings.Contains(strings.Split(pkg.Path(), "/")[0], ".")
}

// held reports whether fun calls a method of a value fd holds rather than
// of a parameter or the receiver itself: a field (r.f.M), an embedded
// field, or a package variable (v.M). Such a method encapsulates what it
// holds; its callers cannot reach the value to call it directly.
func held(info *types.Info, fun ast.Expr, params map[types.Object]int, recv types.Object) bool {
	sel, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	if len(s.Index()) > 1 {
		return true
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok {
		return true
	}
	obj := info.Uses[id]
	_, param := params[obj]
	return !param && (obj == nil || obj != recv)
}

// isAdapter reports whether fd, forwarding to callee, is a method that
// implements a method of an interface its type satisfies, by value or
// pointer, and forwards to something other than a method of its own type:
// presenting another value under the interface is the adapter's job.
func isAdapter(info *types.Info, fd *ast.FuncDecl, callee *types.Func, ifaces map[string][]foreignInterface) bool {
	if fd.Recv == nil {
		return false
	}
	tn := receiverType(info, fd)
	if tn == nil || callee.Signature().Recv() != nil && typeNameOf(callee.Signature().Recv().Type()) == tn {
		return false
	}
	ptr := types.NewPointer(tn.Type())
	for _, list := range ifaces {
		for _, fi := range list {
			if hasMethod(fi.iface, fd.Name.Name) && types.Implements(ptr, fi.iface) {
				return true
			}
		}
	}
	return false
}

// hasMethod reports whether it has a method called name.
func hasMethod(it *types.Interface, name string) bool {
	for i := range it.NumMethods() {
		if it.Method(i).Name() == name {
			return true
		}
	}
	return false
}
