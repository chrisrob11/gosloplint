package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/ignore"
	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

// The names a //gosloplint:ignore directive and the baseline give the
// findings of `gosloplint exp exports`: exp:exports.
const (
	expName     = "exp"
	exportsName = "exports"
)

const exportsUsage = `usage: gosloplint exp exports [flags] [packages]

Experimental: output and flags may change between minor versions.

Reports each exported func, type, var and const that no other package of
the module uses, in the packages named (default: every package of the
module holding the working directory). The whole module is loaded, with its
tests, to find the users. A use from another package's tests counts unless
-tests=false. A const of an exported type of its own package is not
reported while the type is used elsewhere: it is a member of an enum other
packages use. Each finding carries its package's fan-in. It exits 1 on
findings, 0 when clean and 2 on an error. Flags:
`

// exportsConfig is what `gosloplint exp exports` reports, set by its flags
// and by gosloplint baseline's -exp flags.
type exportsConfig struct {
	all   bool
	tests bool
	tags  string
}

// bindExportsFlags binds cfg to fs, each flag name prefixed with prefix.
func bindExportsFlags(fs *flag.FlagSet, prefix string, cfg *exportsConfig) {
	fs.BoolVar(&cfg.all, prefix+"all", false, "report every package, not only those with an internal element in their path, which nothing outside the module can import")
	fs.BoolVar(&cfg.tests, prefix+"tests", true, "count a use from another package's tests; false also reports the symbols only tests use, the testing seams")
	fs.StringVar(&cfg.tags, prefix+"tags", "", "build tags to load the module with, comma separated")
}

// runExports is `gosloplint exp exports`.
func runExports(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("exp exports", exportsUsage, stderr)
	cfg := exportsConfig{}
	bindExportsFlags(fs, "", &cfg)
	rank := fs.Bool("rank", false, "order the findings by their package's fan-in, most depended upon first")
	file := fs.String("baseline", "", "a file written by gosloplint baseline -exp: report a package's findings only once they outnumber its exp:exports count")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var counts baseline.Counts
	if *file != "" {
		var err error
		if counts, err = baseline.Read(*file); err != nil {
			return fail(err)
		}
	}
	found, err := exportsOf(cfg, fs.Args())
	if err != nil {
		return fail(err)
	}
	if *rank {
		slices.SortStableFunc(found, func(a, b unusedExport) int {
			if a.fanIn != b.fanIn {
				return b.fanIn - a.fanIn
			}
			return b.direct - a.direct
		})
	}
	shown, notes := make([]bool, len(found)), make([]string, len(found))
	byPkg := map[string][]int{}
	for i, u := range found {
		byPkg[u.pkg] = append(byPkg[u.pkg], i)
	}
	key := baseline.Key(expName, analysis.Diagnostic{Category: exportsName})
	for pkg, idx := range byPkg {
		baseline.Filter(counts[pkg], slices.Repeat([]string{key}, len(idx)), func(j int, note string) { shown[idx[j]], notes[idx[j]] = true, note })
	}
	var b strings.Builder
	reported := 0
	for i, u := range found {
		if shown[i] {
			reported++
			fmt.Fprintf(&b, "%s:%d:%d: %s%s\n", rel(u.pos.Filename), u.pos.Line, u.pos.Column, u.message(), notes[i])
		}
	}
	if _, err := io.WriteString(stdout, b.String()); err != nil {
		return fail(err)
	}
	if reported > 0 {
		return 1
	}
	return 0
}

// exportsOf loads the module and returns its unused exports under cfg in
// the packages patterns match, every package when there are none.
func exportsOf(cfg exportsConfig, patterns []string) ([]unusedExport, error) {
	var want map[string]bool
	if len(patterns) > 0 {
		named, err := load(packages.NeedName, false, patterns)
		if err != nil {
			return nil, err
		}
		want = map[string]bool{}
		for _, p := range named {
			want[p.PkgPath] = true
		}
	}
	pkgs, err := loadModule(packages.LoadAllSyntax, true, cfg.tags)
	if err != nil {
		return nil, err
	}
	return unusedExports(pkgs, cfg, want), nil
}

// unusedExport is one exported symbol no other package uses: pkg declares
// it, testOnly when other packages' tests use it, and direct and fanIn are
// pkg's fan-in.
type unusedExport struct {
	pkg, kind, name string
	pos             token.Position
	testOnly        bool
	direct, fanIn   int
}

func (u unusedExport) message() string {
	rank := fmt.Sprintf(" (fan-in %d, %d direct)", u.fanIn, u.direct)
	if u.testOnly {
		return fmt.Sprintf("exported %s %s is used outside its package only by tests: unexport it and test it from inside, or add the production caller in the same change%s", u.kind, u.name, rank)
	}
	return fmt.Sprintf("exported %s %s has no user outside its package: unexport it, or add the caller in the same change%s", u.kind, u.name, rank)
}

// symbol names a package-level object across the builds of its package: a
// package with tests loads twice, and each build has its own objects.
type symbol struct{ pkg, name string }

// unusedExports is the unused exports of pkgs, the module's packages loaded
// with syntax, types and tests, in the packages want holds (all when nil),
// ordered by position.
func unusedExports(pkgs []*packages.Package, cfg exportsConfig, want map[string]bool) []unusedExport {
	base := map[string]*packages.Package{}
	for _, p := range pkgs {
		if p.ID == p.PkgPath {
			base[p.PkgPath] = p
		}
	}
	prod, test := uses(pkgs)
	used := reachable(base, prod)
	usedByTests := reachable(base, append(prod, test...))
	linked := linknamed(pkgs)
	ifaces := interfacesByMethod(base)
	graph := importgraph.New(pkgs)
	var out []unusedExport
	for _, path := range slices.Sorted(func(yield func(string) bool) {
		for path := range base {
			if !yield(path) {
				return
			}
		}
	}) {
		p := base[path]
		if p.Name == "main" || want != nil && !want[path] || !cfg.all && !slices.Contains(strings.Split(path, "/"), "internal") {
			continue
		}
		direct, fanIn := graph.FanIn(path)
		for _, f := range p.Syntax {
			if ast.IsGenerated(f) {
				continue
			}
			dirs := ignore.Parse(p.Fset, f)
			for _, id := range exportedNames(f) {
				s := symbol{path, id.Name}
				obj := p.TypesInfo.Defs[id]
				enum := enumOf(obj)
				switch {
				case used[s] || cfg.tests && usedByTests[s] || linked[s] || satisfiesInterface(obj, ifaces):
					continue
				case enum != symbol{} && (used[enum] || cfg.tests && usedByTests[enum]):
					continue
				case slices.ContainsFunc(dirs, func(d *ignore.Directive) bool {
					return d.Analyzer == expName && d.Covers(p.Fset, exportsName, id.Pos())
				}):
					continue
				}
				out = append(out, unusedExport{pkg: path, kind: kindOf(obj), name: id.Name, pos: p.Fset.Position(id.Pos()),
					testOnly: usedByTests[s], direct: direct, fanIn: fanIn})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b unusedExport) int {
		if c := strings.Compare(a.pos.Filename, b.pos.Filename); c != 0 {
			return c
		}
		return a.pos.Offset - b.pos.Offset
	})
	return out
}

// exportedNames is the names of f's exported package-level funcs, types,
// vars and consts; a method is covered by its receiver type.
func exportedNames(f *ast.File) []*ast.Ident {
	var out []*ast.Ident
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.IsExported() {
				out = append(out, d.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if s.Name.IsExported() {
						out = append(out, s.Name)
					}
				case *ast.ValueSpec:
					for _, n := range s.Names {
						if n.IsExported() {
							out = append(out, n)
						}
					}
				}
			}
		}
	}
	return out
}

func kindOf(obj types.Object) string {
	switch obj.(type) {
	case *types.Func:
		return "func"
	case *types.TypeName:
		return "type"
	case *types.Const:
		return "const"
	}
	return "var"
}

// uses is the package-level symbols each package of pkgs uses from another
// package of the module, from production code and from _test.go files.
// Uses resolve through the type checker, so an aliased or dot import
// counts; using a method or field counts as using its receiver's type.
func uses(pkgs []*packages.Package) (prod, test []symbol) {
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		add := func(pos token.Pos, s symbol) {
			if s.pkg == "" || s.pkg == p.PkgPath {
				return
			}
			if strings.HasSuffix(p.Fset.Position(pos).Filename, "_test.go") {
				test = append(test, s)
			} else {
				prod = append(prod, s)
			}
		}
		for id, obj := range p.TypesInfo.Uses {
			add(id.Pos(), symbolOf(obj))
		}
		for sel, s := range p.TypesInfo.Selections {
			add(sel.Pos(), namedSymbol(s.Recv()))
		}
	}
	return prod, test
}

// symbolOf is the package-level symbol obj is or belongs to: itself, or
// for a method its receiver's type; the zero symbol for anything else.
func symbolOf(obj types.Object) symbol {
	if obj.Pkg() == nil {
		return symbol{}
	}
	if fn, ok := obj.(*types.Func); ok {
		if recv := fn.Signature().Recv(); recv != nil {
			return namedSymbol(recv.Type())
		}
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return symbol{}
	}
	return symbol{obj.Pkg().Path(), obj.Name()}
}

// enumOf is the symbol of obj's type when obj is a const of a named type
// declared in its own package, and the zero symbol otherwise.
func enumOf(obj types.Object) symbol {
	c, ok := obj.(*types.Const)
	if !ok {
		return symbol{}
	}
	if s := namedSymbol(c.Type()); s.pkg == c.Pkg().Path() {
		return s
	}
	return symbol{}
}

// namedSymbol is the symbol of the named type t is, or points to.
func namedSymbol(t types.Type) symbol {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return symbol{}
	}
	return symbol{n.Obj().Pkg().Path(), n.Origin().Obj().Name()}
}

// reachable is the symbols seeds hold and every type of their own package
// that a caller holding them can reach: in a func's signature, a var's
// type, and a type's exported fields and methods. A type returned by a used
// constructor cannot be unexported, though no other package names it.
func reachable(base map[string]*packages.Package, seeds []symbol) map[symbol]bool {
	out := map[symbol]bool{}
	var queue []symbol
	mark := func(s symbol) {
		if !out[s] {
			out[s] = true
			queue = append(queue, s)
		}
	}
	for _, s := range seeds {
		mark(s)
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		p := base[s.pkg]
		if p == nil || p.Types == nil {
			continue
		}
		obj := p.Types.Scope().Lookup(s.name)
		if obj == nil {
			continue
		}
		walk := func(t types.Type) {
			walkNamed(t, map[types.Type]bool{}, func(n symbol) {
				if n.pkg == s.pkg {
					mark(n)
				}
			})
		}
		walk(obj.Type())
		if tn, ok := obj.(*types.TypeName); ok {
			surface(tn.Type(), walk)
		}
	}
	return out
}

// surface calls walk with the type of each exported field and method of t.
func surface(t types.Type, walk func(types.Type)) {
	ms := types.NewMethodSet(types.NewPointer(t))
	for i := range ms.Len() {
		if m := ms.At(i).Obj(); m.Exported() {
			walk(m.Type())
		}
	}
	if st, ok := t.Underlying().(*types.Struct); ok {
		for i := range st.NumFields() {
			if f := st.Field(i); f.Exported() {
				walk(f.Type())
			}
		}
	}
}

// walkNamed calls fn with the symbol of each named type t mentions.
func walkNamed(t types.Type, seen map[types.Type]bool, fn func(symbol)) {
	if t == nil || seen[t] {
		return
	}
	seen[t] = true
	switch t := t.(type) {
	case *types.Named:
		fn(namedSymbol(t))
		for i := range t.TypeArgs().Len() {
			walkNamed(t.TypeArgs().At(i), seen, fn)
		}
	case *types.Alias:
		walkNamed(types.Unalias(t), seen, fn)
	case *types.Pointer:
		walkNamed(t.Elem(), seen, fn)
	case *types.Slice:
		walkNamed(t.Elem(), seen, fn)
	case *types.Array:
		walkNamed(t.Elem(), seen, fn)
	case *types.Chan:
		walkNamed(t.Elem(), seen, fn)
	case *types.Map:
		walkNamed(t.Key(), seen, fn)
		walkNamed(t.Elem(), seen, fn)
	case *types.Signature:
		walkNamed(t.Params(), seen, fn)
		walkNamed(t.Results(), seen, fn)
	case *types.Tuple:
		for i := range t.Len() {
			walkNamed(t.At(i).Type(), seen, fn)
		}
	case *types.Struct:
		for i := range t.NumFields() {
			walkNamed(t.Field(i).Type(), seen, fn)
		}
	case *types.Interface:
		for i := range t.NumMethods() {
			walkNamed(t.Method(i).Type(), seen, fn)
		}
	}
}

// linknamed is the symbols a //go:linkname directive in pkgs names, at
// either end: the local name in its own package, and the target.
func linknamed(pkgs []*packages.Package) map[symbol]bool {
	out := map[symbol]bool{}
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			for _, cg := range f.Comments {
				for _, c := range cg.List {
					fields := strings.Fields(c.Text)
					if len(fields) < 2 || fields[0] != "//go:linkname" {
						continue
					}
					out[symbol{strings.TrimSuffix(p.PkgPath, "_test"), fields[1]}] = true
					if len(fields) > 2 {
						if i := strings.LastIndex(fields[2], "."); i > 0 {
							out[symbol{fields[2][:i], fields[2][i+1:]}] = true
						}
					}
				}
			}
		}
	}
	return out
}

// foreignInterface is a named interface type with methods and the path of
// the package declaring it, "" for the universe's error.
type foreignInterface struct {
	pkg   string
	iface *types.Interface
}

// interfacesByMethod indexes every named interface with methods that the
// packages of base declare or import, by the name of its first method.
func interfacesByMethod(base map[string]*packages.Package) map[string][]foreignInterface {
	out := map[string][]foreignInterface{}
	add := func(pkg string, obj types.Object) {
		tn, ok := obj.(*types.TypeName)
		if !ok || tn.IsAlias() {
			return
		}
		if n, ok := tn.Type().(*types.Named); ok && n.TypeParams().Len() > 0 {
			return
		}
		if it, ok := tn.Type().Underlying().(*types.Interface); ok && it.NumMethods() > 0 {
			name := it.Method(0).Name()
			out[name] = append(out[name], foreignInterface{pkg, it})
		}
	}
	add("", types.Universe.Lookup("error"))
	seen := map[*types.Package]bool{}
	var visit func(*types.Package)
	visit = func(tp *types.Package) {
		if seen[tp] {
			return
		}
		seen[tp] = true
		for _, name := range tp.Scope().Names() {
			add(tp.Path(), tp.Scope().Lookup(name))
		}
		for _, imp := range tp.Imports() {
			visit(imp)
		}
	}
	for _, p := range base {
		if p.Types != nil {
			visit(p.Types)
		}
	}
	return out
}

// satisfiesInterface reports whether obj is a type whose value or pointer
// implements an interface of another package: its exported methods then
// serve callers that never name the type.
func satisfiesInterface(obj types.Object, ifaces map[string][]foreignInterface) bool {
	tn, ok := obj.(*types.TypeName)
	if !ok {
		return false
	}
	if n, ok := tn.Type().(*types.Named); !ok || n.TypeParams().Len() > 0 {
		return false
	}
	ptr := types.NewPointer(tn.Type())
	ms := types.NewMethodSet(ptr)
	for i := range ms.Len() {
		for _, fi := range ifaces[ms.At(i).Obj().Name()] {
			if fi.pkg != tn.Pkg().Path() && types.Implements(ptr, fi.iface) {
				return true
			}
		}
	}
	return false
}
