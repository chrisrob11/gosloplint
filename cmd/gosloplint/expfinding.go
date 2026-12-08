package main

import (
	"cmp"
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/ignore"
	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

// expFinding is one finding of a gosloplint exp check: pkg holds it, check
// names it as exp:<check> for the ignore directive and the baseline, and
// direct and fanIn are pkg's fan-in.
type expFinding struct {
	pkg, check, msg string
	pos             token.Position
	direct, fanIn   int
}

// expCheck finds a check's findings in pkgs, the module's packages, in the
// packages want holds (all when nil).
type expCheck func(pkgs []*packages.Package, want map[string]bool) []expFinding

// runFindings is an exp command reporting findings: it binds -rank,
// -baseline and -tags beside the flags bind adds, loads the module, with
// its tests when tests is set, runs check and prints what it finds. It
// exits 1 on findings, 0 when clean and 2 on an error.
func runFindings(name, usage string, args []string, stdout, stderr io.Writer, tests bool, bind func(*flag.FlagSet) expCheck) int {
	fs, fail := subcommand("exp "+name, usage, stderr)
	check := bind(fs)
	tags := fs.String("tags", "", "build tags to load the module with, comma separated")
	rank := fs.Bool("rank", false, "order the findings by their package's fan-in, most depended upon first")
	file := fs.String("baseline", "", "a file written by gosloplint baseline -exp: report a package's findings of a check only once they outnumber its exp:<check> count")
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
	found, err := findExp(*tags, tests, fs.Args(), check)
	if err != nil {
		return fail(err)
	}
	reported, err := printFindings(found, *rank, counts, stdout)
	if err != nil {
		return fail(err)
	}
	if reported > 0 {
		return 1
	}
	return 0
}

// findExp loads the module once, with tags and its tests when tests is
// set, and runs each check over the packages patterns match, every package
// when there are none. The findings carry their package's fan-in and are
// ordered by position.
func findExp(tags string, tests bool, patterns []string, checks ...expCheck) ([]expFinding, error) {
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
	pkgs, err := loadModule(packages.LoadAllSyntax, tests, tags)
	if err != nil {
		return nil, err
	}
	graph := importgraph.New(pkgs)
	var out []expFinding
	for _, check := range checks {
		for _, f := range check(pkgs, want) {
			f.direct, f.fanIn = graph.FanIn(f.pkg)
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b expFinding) int {
		return cmp.Or(strings.Compare(a.pos.Filename, b.pos.Filename), a.pos.Offset-b.pos.Offset)
	})
	return out, nil
}

// printFindings writes found to w as file:line:col: message, each ending
// with its package's fan-in, ordered by it when rank is set, and holds each
// package's findings of a check to its count in counts. It returns how many
// it wrote.
func printFindings(found []expFinding, rank bool, counts baseline.Counts, w io.Writer) (int, error) {
	if rank {
		found = slices.Clone(found)
		slices.SortStableFunc(found, func(a, b expFinding) int {
			return cmp.Or(b.fanIn-a.fanIn, b.direct-a.direct)
		})
	}
	shown, notes := make([]bool, len(found)), make([]string, len(found))
	type group struct{ pkg, key string }
	groups := map[group][]int{}
	for i, f := range found {
		g := group{f.pkg, expKey(f.check)}
		groups[g] = append(groups[g], i)
	}
	for g, idx := range groups {
		baseline.Filter(counts[g.pkg], slices.Repeat([]string{g.key}, len(idx)), func(j int, note string) { shown[idx[j]], notes[idx[j]] = true, note })
	}
	var b strings.Builder
	reported := 0
	for i, f := range found {
		if shown[i] {
			reported++
			fmt.Fprintf(&b, "%s:%d:%d: %s (fan-in %d, %d direct)%s\n", rel(f.pos.Filename), f.pos.Line, f.pos.Column, f.msg, f.fanIn, f.direct, notes[i])
		}
	}
	_, err := io.WriteString(w, b.String())
	return reported, err
}

// expKey is the baseline key of an exp check's findings, exp:<check>.
func expKey(check string) string {
	return baseline.Key(expName, analysis.Diagnostic{Category: check})
}

// directives is the //gosloplint:ignore directives of p's files, by file
// name; a generated file has none.
func directives(p *packages.Package) map[string][]*ignore.Directive {
	out := map[string][]*ignore.Directive{}
	for _, f := range p.Syntax {
		out[p.Fset.Position(f.Pos()).Filename] = ignore.Parse(p.Fset, f)
	}
	return out
}

// ignored reports whether a directive of dirs, a file's, suppresses
// exp:<check> at pos.
func ignored(fset *token.FileSet, dirs []*ignore.Directive, check string, pos token.Pos) bool {
	return slices.ContainsFunc(dirs, func(d *ignore.Directive) bool {
		return d.Analyzer == expName && d.Covers(fset, check, pos)
	})
}

// basePackages is the packages of pkgs that are their package's own build,
// not a test variant, in the packages want holds (all when nil), ordered
// by path.
func basePackages(pkgs []*packages.Package, want map[string]bool) []*packages.Package {
	var out []*packages.Package
	for _, p := range pkgs {
		if p.ID == p.PkgPath && p.TypesInfo != nil && (want == nil || want[p.PkgPath]) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *packages.Package) int { return strings.Compare(a.PkgPath, b.PkgPath) })
	return out
}

// sourceFiles is p's files that are neither generated nor tests.
func sourceFiles(p *packages.Package) []*ast.File {
	var out []*ast.File
	for _, f := range p.Syntax {
		if !ast.IsGenerated(f) && !strings.HasSuffix(p.Fset.Position(f.Pos()).Filename, "_test.go") {
			out = append(out, f)
		}
	}
	return out
}
