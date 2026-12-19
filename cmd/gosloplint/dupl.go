package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/dupl"
	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/clone"
	"github.com/chrisrob11/gosloplint/internal/header"
	"github.com/chrisrob11/gosloplint/internal/ignore"
)

const duplUsage = `usage: gosloplint dupl [flags] [packages]

Reports copied statement runs across all the packages named (default ./...),
the copies the per-package dupl analyzer cannot see. With -baseline, a
package's copies are held to its dupl:cross count, and those within it to
its dupl count (dupl:test between two of its test files). A package that
does not compile is named and left out. It exits 1 on findings, 0 when clean
and 2 on an error, such as a package left out.
Flags:
`

// runDupl is `gosloplint dupl`: the dupl analyzer's detector over every
// package at once.
func runDupl(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("dupl", duplUsage, stderr)
	var cfg clone.Config
	clone.BindFlags(fs, &cfg)
	file := fs.String("baseline", "", "a file written by gosloplint baseline: report a package's copies only once they outnumber its count")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := cfg.Validate(); err != nil {
		return fail(err)
	}
	var counts baseline.Counts
	if *file != "" {
		var err error
		if counts, err = baseline.Read(*file); err != nil {
			return fail(err)
		}
	}
	pkgs, broken := loadSound(packages.NeedName|packages.NeedFiles|packages.NeedSyntax|packages.NeedTypes|packages.NeedTypesInfo, cfg.Tests, fs.Args())
	if len(pkgs) == 0 {
		return fail(broken)
	}
	found := duplicates(pkgs, cfg)
	notes, shown := make([]string, len(found)), make([]bool, len(found))
	byPkg := map[string][]int{}
	for i, c := range found {
		byPkg[c.pkg] = append(byPkg[c.pkg], i)
	}
	for pkg, idx := range byPkg {
		keys := make([]string, len(idx))
		for j, i := range idx {
			keys[j] = found[i].key
		}
		baseline.Filter(counts[pkg], keys, func(j int, note string) { shown[idx[j]], notes[idx[j]] = true, note })
	}
	var b strings.Builder
	reported := 0
	for i, c := range found {
		if !shown[i] {
			continue
		}
		reported++
		pos := pkgs[0].Fset.Position(c.B.Pos)
		fmt.Fprintf(&b, "%s:%d:%d: %s%s\n", rel(pos.Filename), pos.Line, pos.Column, c.Message(rel(c.A.File), c.check), notes[i])
	}
	if _, err := io.WriteString(stdout, b.String()); err != nil {
		return fail(err)
	}
	switch {
	case broken != nil:
		return fail(fmt.Errorf("copies in packages that do not compile are not reported: %w", broken))
	case reported > 0:
		return 1
	}
	return 0
}

// duplicate is a copy `gosloplint dupl` finds: pkg is the import path of
// the package holding the later copy, where it is reported and counted;
// check its check, cross when the earlier copy is in another package, and
// key its baseline Key, dupl:cross for those, else the key the dupl
// analyzer records for it.
type duplicate struct {
	clone.Clone
	pkg, check, key string
}

// duplicates is every copy in pkgs under cfg, in the detector's order, but
// those a //gosloplint:ignore dupl directive (dupl:cross for a copy across
// packages) suppresses at the later copy.
func duplicates(pkgs []*packages.Package, cfg clone.Config) []duplicate {
	fset := pkgs[0].Fset
	d := clone.NewDetector(fset, cfg)
	pkgOf := map[string]string{}
	var dirs []*ignore.Directive
	for _, p := range pkgs {
		if header.Forked(p.PkgPath, p.Syntax) {
			continue
		}
		for _, f := range p.Syntax {
			name := fset.File(f.Pos()).Name()
			if _, seen := pkgOf[name]; seen || !cfg.Includes(p.PkgPath, name) {
				continue
			}
			pkgOf[name] = p.PkgPath
			d.Add(f, p.PkgPath, p.TypesInfo)
			dirs = append(dirs, ignore.Parse(fset, f)...)
		}
	}
	imports := importGraph(pkgs)
	d.GroupBy(func(file string) string { return pkgOf[file] })
	var out []duplicate
	for _, c := range d.Clones() {
		check := c.Check(pkgOf[c.A.File] != pkgOf[c.B.File])
		if check == clone.Cross {
			c.Home = home(imports, c, pkgOf[c.A.File], pkgOf[c.B.File])
		}
		if !slices.ContainsFunc(dirs, func(dir *ignore.Directive) bool {
			return dir.Analyzer == dupl.Analyzer.Name && dir.Covers(fset, check, c.B.Pos)
		}) {
			out = append(out, duplicate{c, pkgOf[c.B.File], check, baseline.Key(dupl.Analyzer.Name, analysis.Diagnostic{Category: check})})
		}
	}
	return out
}

// importGraph maps each of pkgs to the import paths its files name, those of
// a test file left out: only a package's own files can make a cycle.
func importGraph(pkgs []*packages.Package) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, p := range pkgs {
		if out[p.PkgPath] == nil {
			out[p.PkgPath] = map[string]bool{}
		}
		for _, f := range p.Syntax {
			if strings.HasSuffix(p.Fset.File(f.Pos()).Name(), "_test.go") {
				continue
			}
			for _, im := range f.Imports {
				if path, err := strconv.Unquote(im.Path.Value); err == nil {
					out[p.PkgPath][path] = true
				}
			}
		}
	}
	return out
}

// reaches reports whether package from imports to, through any number of
// the packages of graph.
func reaches(graph map[string]map[string]bool, from, to string) bool {
	seen, next := map[string]bool{from: true}, []string{from}
	for len(next) > 0 {
		p := next[0]
		next = next[1:]
		if graph[p][to] {
			return true
		}
		for q := range graph[p] {
			if !seen[q] && graph[q] != nil {
				seen[q] = true
				next = append(next, q)
			}
		}
	}
	return false
}

// home is where the function c's copies, in packages a and b, share can
// live: the one of the two the other depends on already, or a package below
// both. No package imports what a _test.go file declares.
func home(graph map[string]map[string]bool, c clone.Clone, a, b string) string {
	switch {
	case strings.HasSuffix(c.A.File, "_test.go") || strings.HasSuffix(c.B.File, "_test.go"):
		return "a package of test helpers both import, in a file not named _test.go"
	case reaches(graph, b, a):
		return "package " + a + ", which this one already depends on"
	case reaches(graph, a, b):
		return "this package, which " + a + " already depends on"
	}
	return clone.Below
}

// load loads patterns (default ./...) with mode, and their tests if tests is
// set, leaving out each test binary's generated main package. Any package
// that fails to load is an error.
func load(mode packages.LoadMode, tests bool, patterns []string) ([]*packages.Package, error) {
	pkgs, err := loadSound(mode, tests, patterns)
	if err != nil {
		return nil, err
	}
	return pkgs, nil
}

// loadSound is load, but a package that fails to load does not take the
// others with it: it returns those that load and whose imports do, beside
// the error.
func loadSound(mode packages.LoadMode, tests bool, patterns []string) ([]*packages.Package, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	all, err := packages.Load(&packages.Config{Mode: mode, Tests: tests}, patterns...)
	if err != nil {
		return nil, err
	}
	broken := loadErrors("packages", all)
	var out []*packages.Package
	for _, p := range all {
		if !strings.HasSuffix(p.ID, ".test") && loadErrors("", []*packages.Package{p}) == nil {
			out = append(out, p)
		}
	}
	if broken != nil {
		return out, broken
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no packages match %s", strings.Join(patterns, " "))
	}
	return out, nil
}

// rel is name relative to the working directory, when it is below it, as
// written or with its symlinks resolved.
func rel(name string) string {
	wd, err := os.Getwd()
	if err != nil {
		return name
	}
	dirs := []string{wd}
	if resolved, err := filepath.EvalSymlinks(wd); err == nil && resolved != wd {
		dirs = append(dirs, resolved)
	}
	for _, dir := range dirs {
		if r, err := filepath.Rel(dir, name); err == nil && !strings.HasPrefix(r, "..") {
			return r
		}
	}
	return name
}
