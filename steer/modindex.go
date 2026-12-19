package steer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
)

// modPkg is what one package of the module declares, read from source:
// the paths its files import, the method names of each receiver type,
// the types its struct types embed, as import path and name, and in names
// every package-qualified name and selector its files read: "path.Name"
// for an import's, with inInterface before it in an interface type,
// ".Name" for any, and asMap and the name of a field or parameter asserted to
// a map[string]any outside the tests. walkers are the
// functions outside the tests that walk nested maps key by key.
type modPkg struct {
	dir, name string
	imports   map[string]bool
	methods   map[string]map[string]bool
	embeds    map[string]bool
	names     map[string]bool
	walkers   []string
}

// modules caches each module's packages by its root directory: read once
// per process, as every package of a module asks the same question.
var modules sync.Map // root -> *moduleOnce

type moduleOnce struct {
	once sync.Once
	pkgs []*modPkg
}

// moduleRoot is the directory holding the go.mod of dir's module, or ""
// when that module's path does not cover pkgPath (a GOPATH package).
func moduleRoot(dir, pkgPath string) string {
	for d := dir; ; {
		if data, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			mod := modfile.ModulePath(data)
			if mod == "" || pkgPath != mod && !strings.HasPrefix(pkgPath, mod+"/") {
				return ""
			}
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

// modulePackages reads every package of the module rooted at root, test
// files included, skipping vendor, testdata, hidden directories and
// nested modules.
func modulePackages(root string) []*modPkg {
	v, _ := modules.LoadOrStore(root, &moduleOnce{})
	m := v.(*moduleOnce)
	m.once.Do(func() { m.pkgs = readModule(root) })
	return m.pkgs
}

func readModule(root string) []*modPkg {
	byKey := map[string]*modPkg{}
	var out []*modPkg
	fset := token.NewFileSet()
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			// An unreadable entry ends the walk of its directory.
			return filepath.SkipDir
		case d.IsDir():
			name := d.Name()
			if p != root && (name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil && p != root {
				return filepath.SkipDir
			}
			return nil
		case !strings.HasSuffix(p, ".go"):
			return nil
		}
		f, _ := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if f == nil {
			return nil
		}
		dir := filepath.Dir(p)
		key := dir + "\x00" + f.Name.Name
		pkg := byKey[key]
		if pkg == nil {
			pkg = &modPkg{dir: dir, name: f.Name.Name, imports: map[string]bool{}, methods: map[string]map[string]bool{}, embeds: map[string]bool{}, names: map[string]bool{}}
			byKey[key] = pkg
			out = append(out, pkg)
		}
		pkg.add(f)
		if !strings.HasSuffix(p, "_test.go") {
			pkg.addMapReads(f)
		}
		return nil
	})
	return out
}

// add records f's imports, methods and embedded imported types.
func (p *modPkg) add(f *ast.File) {
	local := map[string]string{}
	for _, im := range f.Imports {
		ip, err := strconv.Unquote(im.Path.Value)
		if err != nil {
			continue
		}
		p.imports[ip] = true
		name := path.Base(ip)
		if im.Name != nil {
			name = im.Name.Name
		}
		local[name] = ip
	}
	var read func(prefix string) func(ast.Node) bool
	read = func(prefix string) func(ast.Node) bool {
		return func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.InterfaceType:
				if prefix == "" {
					ast.Inspect(n, read(inInterface))
				}
			case *ast.SelectorExpr:
				p.names["."+n.Sel.Name] = true
				if x, ok := n.X.(*ast.Ident); ok && local[x.Name] != "" {
					p.names[prefix+local[x.Name]+"."+n.Sel.Name] = true
				}
			}
			return true
		}
	}
	ast.Inspect(f, read(""))
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if recv, method, ok := strings.Cut(funcName(decl), "."); ok {
				if p.methods[recv] == nil {
					p.methods[recv] = map[string]bool{}
				}
				p.methods[recv][method] = true
			}
		case *ast.GenDecl:
			ast.Inspect(decl, func(n ast.Node) bool {
				if st, ok := n.(*ast.StructType); ok {
					p.addEmbeds(st, local)
				}
				return true
			})
		}
	}
}

// asMap goes before the name of a field f asserted to a map,
// x.f.(map[string]any), and before that of a function asserting its
// parameter i, as mapParam spells it.
const asMap = "as map "

func mapParam(fn string, i int) string { return fn + " " + strconv.Itoa(i) }

func hasMapWalk(body *ast.BlockStmt) bool {
	for n := range ast.Preorder(body) {
		switch n := n.(type) {
		case *ast.ForStmt:
			if walksMaps(n.Body) {
				return true
			}
		case *ast.RangeStmt:
			if walksMaps(n.Body) {
				return true
			}
		}
	}
	return false
}

// walksMaps reports whether loop goes down nested maps by keys known only
// when it runs: it asserts a variable to a map[string]any, indexes that map
// by something other than a literal, and sets the variable for the next round.
func walksMaps(loop *ast.BlockStmt) bool {
	from := map[string]string{} // the map's name -> the variable asserted
	set, stepped := map[string]bool{}, map[string]bool{}
	for n := range ast.Preorder(loop) {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if ta, ok := ast.Unparen(n.Rhs[0]).(*ast.TypeAssertExpr); ok && stringMapType(ta.Type) {
				from[identName(n.Lhs[0])] = identName(ta.X)
			}
			if n.Tok == token.ASSIGN {
				for _, l := range n.Lhs {
					set[identName(l)] = true
				}
			}
		case *ast.TypeSwitchStmt:
			bind, ok := n.Assign.(*ast.AssignStmt)
			if !ok {
				continue
			}
			for _, s := range n.Body.List {
				if slices.ContainsFunc(s.(*ast.CaseClause).List, stringMapType) {
					from[identName(bind.Lhs[0])] = identName(bind.Rhs[0].(*ast.TypeAssertExpr).X)
				}
			}
		case *ast.IndexExpr:
			if _, literal := n.Index.(*ast.BasicLit); !literal {
				stepped[identName(n.X)] = true
			}
		}
	}
	for m, v := range from {
		if m != "" && v != "" && stepped[m] && set[v] {
			return true
		}
	}
	return false
}

// stringMapType reports whether e spells map[string]any.
func stringMapType(e ast.Expr) bool {
	t, ok := e.(*ast.MapType)
	return ok && identName(t.Key) == "string" && anyName(t.Value)
}

func (p *modPkg) addMapReads(f *ast.File) {
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil && hasMapWalk(fd.Body) {
			p.walkers = append(p.walkers, funcName(fd))
		}
		params := map[string]string{}
		if fd, ok := decl.(*ast.FuncDecl); ok {
			i := 0
			for _, field := range fd.Type.Params.List {
				for _, name := range field.Names {
					params[name.Name] = mapParam(funcName(fd), i)
					i++
				}
			}
		}
		for n := range ast.Preorder(decl) {
			ta, ok := n.(*ast.TypeAssertExpr)
			if !ok {
				continue
			}
			if !stringMapType(ta.Type) {
				continue
			}
			if sel, ok := ta.X.(*ast.SelectorExpr); ok {
				p.names[asMap+sel.Sel.Name] = true
			} else if param := params[identName(ta.X)]; param != "" {
				p.names[asMap+param] = true
			}
		}
	}
}

// anyName reports whether e spells any or interface{}.
func anyName(e ast.Expr) bool {
	it, ok := e.(*ast.InterfaceType)
	return identName(e) == "any" || ok && len(it.Methods.List) == 0
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func (p *modPkg) addEmbeds(st *ast.StructType, local map[string]string) {
	for _, field := range st.Fields.List {
		if len(field.Names) > 0 {
			continue
		}
		e := field.Type
		if star, ok := e.(*ast.StarExpr); ok {
			e = star.X
		}
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		if x, ok := sel.X.(*ast.Ident); ok && local[x.Name] != "" {
			p.embeds[local[x.Name]+"."+sel.Sel.Name] = true
		}
	}
}

// byNameAlone is the fewest methods an interface has for a type of another
// package with every one of them by name to count as an implementation
// even when that package does not import this one: a recorder mock built
// for the interface (etcd's mockstorage.StorageRecorder for Storage).
const byNameAlone = 3

// implementedElsewhere reports whether a package of the module other than
// this one embeds named, an interface of this package, in a struct (a test
// double or a decorator), or declares a type with every method of it by
// name, importing this package or, for byNameAlone methods or more, not.
// An interface with an unexported method is matched by embedding alone.
func (c *checker) implementedElsewhere(named *types.Named) bool {
	pkgs, _ := c.module()
	it := named.Underlying().(*types.Interface)
	self := c.pass.Pkg.Path()
	qualified := self + "." + named.Obj().Name()
	for _, p := range pkgs {
		if c.isSelf(p) {
			continue
		}
		if p.embeds[qualified] {
			return true
		}
		if (p.imports[self] || it.NumMethods() >= byNameAlone) && !sealed(it) && hasAllMethods(p.methods, it) {
			return true
		}
	}
	return false
}

// module is the packages of the pass's module, and whether there is one.
func (c *checker) module() ([]*modPkg, bool) {
	dir := c.dir()
	if dir == "" {
		return nil, false
	}
	root := moduleRoot(dir, c.pass.Pkg.Path())
	if root == "" {
		return nil, false
	}
	return modulePackages(root), true
}

// dir is the directory of the package's files, "" for a package of none.
func (c *checker) dir() string {
	if len(c.pass.Files) == 0 {
		return ""
	}
	return filepath.Dir(c.pass.Fset.Position(c.pass.Files[0].Pos()).Filename)
}

func (c *checker) isSelf(p *modPkg) bool {
	return p.dir == c.dir() && p.name == c.pass.Pkg.Name()
}

// inInterface marks a name of modPkg.names that an interface's method or
// embedding spells.
const inInterface = "interface "

// namedElsewhere reports whether another package of the module, an
// external test package included, reads name: "path.Name" for a
// package-level one, ".Name" for a method, inInterface before the first for
// one an interface there spells. known is false where the module
// cannot be read.
func (c *checker) namedElsewhere(name string) (named, known bool) {
	pkgs, ok := c.module()
	for _, p := range pkgs {
		if !c.isSelf(p) && p.names[name] {
			return true, true
		}
	}
	return false, ok
}

// hasAllMethods reports whether one receiver in methods has every method
// of it by name.
func hasAllMethods(methods map[string]map[string]bool, it *types.Interface) bool {
	for _, ms := range methods {
		all := true
		for m := range it.Methods() {
			all = all && ms[m.Name()]
		}
		if all {
			return true
		}
	}
	return false
}
