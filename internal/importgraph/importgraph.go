// Package importgraph is a module's package import graph and each package's
// fan-in: how many of the module's packages import it, directly and
// transitively. A package imported by many others is expensive to change,
// so its findings rank first.
package importgraph

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Graph is the import edges among one module's packages, built from their
// production code: an import made only by a test does not make a package
// depended upon.
type Graph struct {
	// importers maps a package path to the module packages importing it,
	// and imports to the module packages it imports.
	importers, imports map[string][]string
	// dirs maps a package's directory, symlinks resolved, to its path.
	dirs map[string]string
	// testImports maps a package path to the module packages its test
	// builds import, the external test package's included.
	testImports map[string]map[string]bool
}

// New is the graph of pkgs, a module's packages loaded with at least
// packages.NeedName, NeedFiles and NeedImports. Test variants (an ID with
// a " [" suffix) and the generated test mains are left out of the edges;
// their directories still map to the package under test.
func New(pkgs []*packages.Package) *Graph {
	g := &Graph{
		importers: map[string][]string{}, imports: map[string][]string{},
		dirs: map[string]string{}, testImports: map[string]map[string]bool{},
	}
	in := map[string]bool{}
	for _, p := range pkgs {
		if isBase(p) {
			in[p.PkgPath] = true
		}
	}
	for _, p := range pkgs {
		if strings.HasSuffix(p.ID, ".test") {
			continue
		}
		for _, files := range [][]string{p.GoFiles, p.OtherFiles, p.IgnoredFiles} {
			for _, f := range files {
				if dir := realDir(f); dir != "" {
					if _, seen := g.dirs[dir]; !seen || isBase(p) {
						g.dirs[dir] = strings.TrimSuffix(p.PkgPath, "_test")
					}
				}
			}
		}
		if !isBase(p) {
			g.addTestImports(p, in)
			continue
		}
		g.imports[p.PkgPath] = []string{}
		for path := range p.Imports {
			if in[path] && path != p.PkgPath {
				g.importers[path] = append(g.importers[path], p.PkgPath)
				g.imports[p.PkgPath] = append(g.imports[p.PkgPath], path)
			}
		}
	}
	for _, list := range g.importers {
		sort.Strings(list)
	}
	for _, list := range g.imports {
		sort.Strings(list)
	}
	return g
}

// Packages is the paths of the module's packages, sorted.
func (g *Graph) Packages() []string {
	out := make([]string, 0, len(g.imports))
	for path := range g.imports {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

// FanOut is how many module packages path imports directly.
func (g *Graph) FanOut(path string) int {
	return len(g.imports[path])
}

// Imports is the module packages path imports directly, sorted.
func (g *Graph) Imports(path string) []string {
	return slices.Clone(g.imports[path])
}

// Importers is the module packages importing path directly, sorted.
func (g *Graph) Importers(path string) []string {
	return slices.Clone(g.importers[path])
}

// addTestImports records the module imports of p, a test variant.
func (g *Graph) addTestImports(p *packages.Package, in map[string]bool) {
	from := strings.TrimSuffix(p.PkgPath, "_test")
	for path := range p.Imports {
		if !in[path] || path == from {
			continue
		}
		if g.testImports[from] == nil {
			g.testImports[from] = map[string]bool{}
		}
		g.testImports[from][path] = true
	}
}

// AddOtherBuilds adds the imports of the Go files pkgs left out under the
// current build configuration (routes_linux.go on macOS, a file behind a
// build tag), so a package imported only by another platform's build still
// counts that importer. pkgs is what New was given; a file that fails to
// parse is skipped.
func (g *Graph) AddOtherBuilds(pkgs []*packages.Package) {
	fset := token.NewFileSet()
	for _, p := range pkgs {
		if !isBase(p) {
			continue
		}
		for _, name := range p.IgnoredFiles {
			if !strings.HasSuffix(name, ".go") {
				continue
			}
			f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
			if err != nil {
				continue
			}
			for _, spec := range f.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil || path == p.PkgPath {
					continue
				}
				if _, in := g.imports[path]; !in {
					continue
				}
				if strings.HasSuffix(name, "_test.go") {
					if g.testImports[p.PkgPath] == nil {
						g.testImports[p.PkgPath] = map[string]bool{}
					}
					g.testImports[p.PkgPath][path] = true
				} else if !slices.Contains(g.importers[path], p.PkgPath) {
					g.importers[path] = append(g.importers[path], p.PkgPath)
					g.imports[p.PkgPath] = append(g.imports[p.PkgPath], path)
					sort.Strings(g.importers[path])
					sort.Strings(g.imports[p.PkgPath])
				}
			}
		}
	}
}

// TestImports reports whether a test of from, in its package or in its
// external test package, imports to directly; it holds only for packages
// loaded with their tests.
func (g *Graph) TestImports(from, to string) bool {
	return g.testImports[from][to]
}

// TestImporters is the module packages whose tests import path directly,
// sorted, as TestImports reports them.
func (g *Graph) TestImporters(path string) []string {
	var out []string
	for from, to := range g.testImports {
		if to[path] {
			out = append(out, from)
		}
	}
	sort.Strings(out)
	return out
}

// DependsOn reports whether from imports to through any chain of imports.
func (g *Graph) DependsOn(from, to string) bool {
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, imp := range g.imports[next] {
			if imp == to {
				return true
			}
			if !seen[imp] {
				seen[imp] = true
				queue = append(queue, imp)
			}
		}
	}
	return false
}

// isBase reports whether p is a package's own build, not a test variant or
// a test main.
func isBase(p *packages.Package) bool {
	return p.ID == p.PkgPath
}

// FanIn is how many module packages import path directly, and how many
// import it at all, through any chain of imports.
func (g *Graph) FanIn(path string) (direct, transitive int) {
	seen := map[string]bool{path: true}
	queue := []string{path}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, imp := range g.importers[next] {
			if !seen[imp] {
				seen[imp] = true
				queue = append(queue, imp)
			}
		}
	}
	return len(g.importers[path]), len(seen) - 1
}

// PackageOf is the path of the module package whose directory holds file,
// a path absolute or relative to the working directory; false when no
// package does.
func (g *Graph) PackageOf(file string) (string, bool) {
	p, ok := g.dirs[realDir(file)]
	return p, ok
}

// realDir is the absolute directory of file with symlinks resolved, so a
// path through /tmp and one through /private/tmp agree; "" when it cannot
// be resolved.
func realDir(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return ""
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return ""
	}
	return dir
}
