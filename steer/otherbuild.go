package steer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// declared is what some of the package's files the pass does not
// type-check declare, read from their source: the files the build
// constraints leave out (_windows.go beside _unix.go), or its test files.
type declared struct {
	// funcs are the functions and methods, F or T.M.
	funcs map[string]bool
	// methods are the method names declared on each receiver type name.
	methods map[string]map[string]bool
	// embeds are the type names each struct type embeds.
	embeds map[string][]string
	// sets are the field names a composite literal keys or an assignment
	// sets through a selector.
	sets map[string]bool
}

// otherFiles is what the pass's ignored non-test files declare, read once.
func (c *checker) otherFiles() *declared {
	if c.other == nil {
		var names []string
		for _, name := range c.pass.IgnoredFiles {
			if !strings.HasSuffix(name, "_test.go") {
				names = append(names, name)
			}
		}
		c.other = c.parseDecls(names)
	}
	return c.other
}

// testFiles is what the package's own _test.go files in its directory
// declare, read once: a fake there implements an interface as well as a
// type of the package does.
func (c *checker) testFiles() *declared {
	if c.tests == nil {
		var names []string
		if len(c.pass.Files) > 0 {
			dir := filepath.Dir(c.pass.Fset.Position(c.pass.Files[0].Pos()).Filename)
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), "_test.go") {
					names = append(names, filepath.Join(dir, e.Name()))
				}
			}
		}
		c.tests = c.parseDecls(names)
	}
	return c.tests
}

// parseDecls reads the declarations of those of files in the package
// (not an external _test package). A file that does not parse counts for
// what parses.
func (c *checker) parseDecls(files []string) *declared {
	d := &declared{funcs: map[string]bool{}, methods: map[string]map[string]bool{}, embeds: map[string][]string{}, sets: map[string]bool{}}
	fset := token.NewFileSet()
	for _, name := range files {
		src, err := c.pass.ReadFile(name)
		if err != nil {
			src, err = os.ReadFile(name)
		}
		if err != nil {
			continue
		}
		f, _ := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if f == nil || f.Name.Name != c.pass.Pkg.Name() {
			continue
		}
		d.addSets(f)
		for _, decl := range f.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				d.addFunc(funcName(decl))
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						d.addEmbeds(ts)
					}
				}
			}
		}
	}
	return d
}

// addSets records the fields f's composite literals key and its
// assignments set through a selector.
func (d *declared) addSets(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			if id, ok := n.Key.(*ast.Ident); ok {
				d.sets[id.Name] = true
			}
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok {
					d.sets[sel.Sel.Name] = true
				}
			}
		}
		return true
	})
}

// setsField reports whether a field of one of names is set.
func (d *declared) setsField(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return d.sets[n] })
}

func (d *declared) addFunc(name string) {
	d.funcs[name] = true
	if recv, method, ok := strings.Cut(name, "."); ok {
		if d.methods[recv] == nil {
			d.methods[recv] = map[string]bool{}
		}
		d.methods[recv][method] = true
	}
}

func (d *declared) addEmbeds(ts *ast.TypeSpec) {
	st, ok := ts.Type.(*ast.StructType)
	if !ok {
		return
	}
	for _, field := range st.Fields.List {
		if len(field.Names) > 0 {
			continue
		}
		e := field.Type
		if star, ok := e.(*ast.StarExpr); ok {
			e = star.X
		}
		if id := identOf(e); id != nil {
			d.embeds[ts.Name.Name] = append(d.embeds[ts.Name.Name], id.Name)
		}
	}
}

// implements reports whether a type other than impl has every method of
// it, the interface named name, by name, or embeds it.
func (d *declared) implements(it *types.Interface, name string, impl types.Type) bool {
	if p, ok := impl.(*types.Pointer); ok {
		impl = p.Elem()
	}
	self := ""
	if named, ok := impl.(*types.Named); ok {
		self = named.Obj().Name()
	}
	for _, embeds := range d.embeds {
		for _, e := range embeds {
			if e == name {
				return true
			}
		}
	}
	for recv, methods := range d.methods {
		if recv == self {
			continue
		}
		all := true
		for m := range it.Methods() {
			all = all && methods[m.Name()]
		}
		if all {
			return true
		}
	}
	return false
}
