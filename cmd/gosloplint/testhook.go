package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// testHookSuffixes end the name of a hook made for tests.
var testHookSuffixes = []string{"ForTest", "ForTests", "ForTesting"}

// hookDecl is one package-level symbol of non-test code testhook weighs.
type hookDecl struct {
	unit  fileUnit
	name  *ast.Ident
	obj   types.Object
	file  string // the declaration's file and offsets: its own uses do not count
	start int
	end   int
	prod  bool         // used outside its declaration by non-test code
	test  bool         // used by a test
	named bool         // named ...ForTest(s|ing)
	block *ast.GenDecl // a const's block, an enumeration when non-test code uses a sibling
	quiet bool         // weighed only for its block: exported API, not reported
}

// testHooks is the testhook findings of units, every file of the module:
// a func, method, var, const or type of non-test code that only tests
// use, or a func, method or var named for tests, in the packages want
// holds (all when nil). Exported symbols, which other packages and modules
// may use as API, count as used only by tests only in a main package,
// unless all is set; a name made for tests counts everywhere.
func testHooks(pkgs []*packages.Package, units []fileUnit, want map[string]bool, all bool) []expFinding {
	decls := hookDecls(pkgs, units, want, all)
	if len(decls) == 0 {
		return nil
	}
	countUses(pkgs, decls)
	enumerated := map[*ast.GenDecl]bool{}
	for _, d := range decls {
		if d.block != nil && d.prod {
			enumerated[d.block] = true
		}
	}
	var out []expFinding
	for _, d := range sortedHooks(decls) {
		var msg string
		switch {
		case d.named:
			msg = fmt.Sprintf("%s is a test hook in non-test code: move it to a _test.go file of the package", d.obj.Name())
		case d.quiet:
			continue
		case d.test && !d.prod && !enumerated[d.block]:
			msg = fmt.Sprintf("%s is used only by tests: move it to a _test.go file, or test through the code that would use it", d.obj.Name())
		default:
			continue
		}
		if f, ok := d.unit.finding(testhookName, d.name.Pos(), msg); ok {
			out = append(out, f)
		}
	}
	return out
}

// hookDecls is the symbols of units' non-test files testhook weighs,
// keyed by their object.
func hookDecls(pkgs []*packages.Package, units []fileUnit, want map[string]bool, all bool) map[symbol]*hookDecl {
	ifaces := moduleInterfaces(pkgs)
	linked := linknamed(pkgs)
	elsewhere, selected := ignoredNames(pkgs)
	support := testSupport(pkgs)
	promoted := promotedMethods(pkgs, ifaces)
	out := map[symbol]*hookDecl{}
	add := func(u fileUnit, id *ast.Ident, node ast.Node, block *ast.GenDecl) {
		obj := u.pkg.TypesInfo.Defs[id]
		if obj == nil || id.Name == "_" || id.Name == "init" || id.Name == "main" {
			return
		}
		if fn, ok := obj.(*types.Func); ok && (implementsMethod(fn, ifaces) || promoted[fn]) {
			return
		}
		key := hookKey(obj)
		if linked[symbol{u.path, key}] || elsewhere[u.path][id.Name] || selected[id.Name] {
			return
		}
		exported := obj.Exported()
		if fn, ok := obj.(*types.Func); ok && fn.Signature().Recv() != nil {
			tn := typeNameOf(fn.Signature().Recv().Type())
			exported = exported && tn != nil && tn.Exported()
		}
		quiet := exported && !all && u.pkg.Types.Name() != "main"
		hookable := block == nil || block.Tok == token.VAR
		if block != nil && block.Tok != token.CONST {
			block = nil
		}
		named := hookable && slices.ContainsFunc(testHookSuffixes, func(s string) bool { return strings.HasSuffix(id.Name, s) })
		from, to := u.pkg.Fset.Position(node.Pos()), u.pkg.Fset.Position(node.End())
		out[symbol{u.path, key}] = &hookDecl{unit: u, name: id, obj: obj, file: from.Filename, start: from.Offset, end: to.Offset, named: named, block: block, quiet: quiet}
	}
	for _, u := range units {
		if u.test || support[u.path] || want != nil && !want[u.path] {
			continue
		}
		for _, d := range u.file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !cgoExport(d) {
					add(u, d.Name, d, nil)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, id := range s.Names {
							add(u, id, s, d)
						}
					case *ast.TypeSpec:
						add(u, s.Name, s, d)
					}
				}
			}
		}
	}
	return out
}

// countUses marks each of decls used by tests or by non-test code, from
// every use in pkgs outside its own declaration. A use from an Example
// func counts as non-test: the example documents the symbol.
func countUses(pkgs []*packages.Package, decls map[symbol]*hookDecl) {
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		examples := map[string][][2]int{}
		for _, f := range p.Syntax {
			name := p.Fset.Position(f.Pos()).Filename
			if strings.HasSuffix(name, "_test.go") {
				examples[name] = exampleRanges(p.Fset, f)
			}
		}
		for id, obj := range p.TypesInfo.Uses {
			s, ok := hookSymbol(obj)
			d := decls[s]
			if !ok || d == nil {
				continue
			}
			pos := p.Fset.Position(id.Pos())
			if pos.Filename == d.file && d.start <= pos.Offset && pos.Offset < d.end {
				continue
			}
			ranges, test := examples[pos.Filename]
			if test && !slices.ContainsFunc(ranges, func(r [2]int) bool { return r[0] <= pos.Offset && pos.Offset < r[1] }) {
				d.test = true
			} else {
				d.prod = true
			}
		}
	}
}

// hookSymbol is the symbol obj names when it is package-level: a func,
// var, const or type of a package's scope, or a method.
func hookSymbol(obj types.Object) (symbol, bool) {
	if obj == nil || obj.Pkg() == nil {
		return symbol{}, false
	}
	if fn, ok := obj.(*types.Func); ok && fn.Signature().Recv() != nil {
		return symbol{obj.Pkg().Path(), hookKey(fn.Origin())}, true
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return symbol{}, false
	}
	return symbol{obj.Pkg().Path(), obj.Name()}, true
}

// exampleRanges is the offsets of the Example funcs of f, a test file.
func exampleRanges(fset *token.FileSet, f *ast.File) [][2]int {
	var out [][2]int
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && strings.HasPrefix(fd.Name.Name, "Example") {
			out = append(out, [2]int{fset.Position(fd.Pos()).Offset, fset.Position(fd.End()).Offset})
		}
	}
	return out
}

// hookKey is obj's name as linknamed keys it: Type.Method for a method.
func hookKey(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok && fn.Signature().Recv() != nil {
		if tn := typeNameOf(fn.Signature().Recv().Type()); tn != nil {
			return tn.Name() + "." + fn.Name()
		}
	}
	return obj.Name()
}

// cgoExport reports whether fd is exported to C, which uses it unseen.
func cgoExport(fd *ast.FuncDecl) bool {
	return fd.Doc != nil && slices.ContainsFunc(fd.Doc.List, func(c *ast.Comment) bool {
		return strings.HasPrefix(c.Text, "//export ")
	})
}

// ignoredNames is, per package, the identifiers of its non-test files the
// build left out (another GOOS's, or behind a build tag), and the names
// any of those files selects (x.Name): a symbol those use is not
// test-only, though the loaded build cannot see it.
func ignoredNames(pkgs []*packages.Package) (map[string]map[string]bool, map[string]bool) {
	out := map[string]map[string]bool{}
	selected := map[string]bool{}
	fset := token.NewFileSet()
	for _, p := range pkgs {
		if p.ID != p.PkgPath || out[p.PkgPath] != nil {
			continue
		}
		names := map[string]bool{}
		out[p.PkgPath] = names
		for _, name := range p.IgnoredFiles {
			if strings.HasSuffix(name, "_test.go") || !strings.HasSuffix(name, ".go") {
				continue
			}
			f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Ident:
					names[n.Name] = true
				case *ast.SelectorExpr:
					selected[n.Sel.Name] = true
				}
				return true
			})
		}
	}
	return out, selected
}

// testSupport is the packages that exist for other packages' tests: each
// is imported by the test of another package, and by no non-test code
// but its own and that of other test-support packages. Their symbols are
// shared by tests across packages, so no _test.go file could hold them.
func testSupport(pkgs []*packages.Package) map[string]bool {
	prodBy := map[string]map[string]bool{}
	out := map[string]bool{}
	for _, p := range pkgs {
		if strings.HasSuffix(p.ID, ".test") {
			continue
		}
		base := p.ID == p.PkgPath
		for _, imp := range p.Imports {
			if imp.PkgPath == p.PkgPath || imp.PkgPath == strings.TrimSuffix(p.PkgPath, "_test") {
				continue
			}
			if base {
				if prodBy[imp.PkgPath] == nil {
					prodBy[imp.PkgPath] = map[string]bool{}
				}
				prodBy[imp.PkgPath][p.PkgPath] = true
			} else {
				out[imp.PkgPath] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for path := range out {
			for by := range prodBy[path] {
				if !out[by] {
					delete(out, path)
					changed = true
					break
				}
			}
		}
	}
	return out
}

// promotedMethods is the methods of embedded fields that a struct type of
// pkgs, embedding them, needs to satisfy one of ifaces: the struct, not
// the field's type, implements the interface.
func promotedMethods(pkgs []*packages.Package, ifaces []moduleIface) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		for _, obj := range p.TypesInfo.Defs {
			tn, ok := obj.(*types.TypeName)
			if !ok || tn.IsAlias() || !embeds(tn.Type()) {
				continue
			}
			ptr := types.NewPointer(tn.Type())
			for _, mi := range ifaces {
				if mi.generic || !types.Implements(ptr, mi.iface) {
					continue
				}
				for i := range mi.iface.NumMethods() {
					m := mi.iface.Method(i)
					if fn, ok := lookupMethod(ptr, m); ok {
						out[fn.Origin()] = true
					}
				}
			}
		}
	}
	return out
}

// embeds reports whether t is a struct with an embedded field.
func embeds(t types.Type) bool {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := range st.NumFields() {
		if st.Field(i).Embedded() {
			return true
		}
	}
	return false
}

// lookupMethod is the method of t that m resolves to.
func lookupMethod(t types.Type, m *types.Func) (*types.Func, bool) {
	obj, _, _ := types.LookupFieldOrMethod(t, true, m.Pkg(), m.Name())
	fn, ok := obj.(*types.Func)
	return fn, ok
}

// sortedHooks is decls in source order.
func sortedHooks(decls map[symbol]*hookDecl) []*hookDecl {
	out := make([]*hookDecl, 0, len(decls))
	for _, d := range decls {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *hookDecl) int {
		pa, pb := a.unit.pkg.Fset.Position(a.name.Pos()), b.unit.pkg.Fset.Position(b.name.Pos())
		if c := strings.Compare(pa.Filename, pb.Filename); c != 0 {
			return c
		}
		return pa.Offset - pb.Offset
	})
	return out
}
