package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/errtext"
	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/ignore"
)

const errtextUsage = `usage: gosloplint errtext [flags] [packages]

Reports, across all the packages named (default ./...), each package-level
sentinel (errors.New or fmt.Errorf of a constant message) whose message an
exported sentinel of another package declares too: errors.Is against one
never matches the other. The errtext analyzer sees one package at a time and
cannot. With -baseline, a package is held to its errtext:dup count. It exits
1 on findings, 0 when clean and 2 on an error. Flags:
`

// errtextDupKey is the baseline key of a duplicate sentinel.
var errtextDupKey = baseline.Key(errtext.Analyzer.Name, analysis.Diagnostic{Category: errtext.Dup})

// runErrtext is `gosloplint errtext`: the duplicate sentinels of every
// package at once.
func runErrtext(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("errtext", errtextUsage, stderr)
	file := fs.String("baseline", "", "a file written by gosloplint baseline: report a package's duplicate sentinels only once they outnumber its count")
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
	pkgs, err := load(packages.NeedName|packages.NeedFiles|packages.NeedSyntax|packages.NeedTypes|packages.NeedTypesInfo, false, fs.Args())
	if err != nil {
		return fail(err)
	}
	found := duplicateSentinels(pkgs)
	notes, shown := make([]string, len(found)), make([]bool, len(found))
	byPkg := map[string][]int{}
	for i, d := range found {
		byPkg[d.Pkg] = append(byPkg[d.Pkg], i)
	}
	for pkg, idx := range byPkg {
		keys := make([]string, len(idx))
		for j := range idx {
			keys[j] = errtextDupKey
		}
		baseline.Filter(counts[pkg], keys, func(j int, note string) { shown[idx[j]], notes[idx[j]] = true, note })
	}
	var b strings.Builder
	reported := 0
	for i, d := range found {
		if !shown[i] {
			continue
		}
		reported++
		pos := pkgs[0].Fset.Position(d.Pos)
		fmt.Fprintf(&b, "%s:%d:%d: %s%s\n", rel(pos.Filename), pos.Line, pos.Column, d.Text(), notes[i])
	}
	if _, err := io.WriteString(stdout, b.String()); err != nil {
		return fail(err)
	}
	if reported > 0 {
		return 1
	}
	return 0
}

// relation is errtext.Related over pkgs: an error of a package meets a
// sentinel when one of their packages imports the other, directly or not,
// or a package that matches the sentinel with errors.Is imports the
// error's package or is it. Its errtext.Mixed: a package matches both
// sentinels with errors.Is. reaches reports whether the package at from
// imports the one at to, directly or not, and direct whether it does so
// itself.
func relation(pkgs []*packages.Package) (related errtext.Related, mixed errtext.Mixed, reaches, direct func(from, to string) bool) {
	imports := map[string][]string{}
	users := map[string][]string{}
	matched := func(p *packages.Package, n ast.Node) {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return
		}
		if fn, ok := typeutil.Callee(p.TypesInfo, call).(*types.Func); !ok || fn.Pkg() == nil || fn.Pkg().Path() != "errors" || fn.Name() != "Is" {
			return
		}
		target := ast.Unparen(call.Args[1])
		if sel, ok := target.(*ast.SelectorExpr); ok {
			target = sel.Sel
		}
		if id, ok := target.(*ast.Ident); ok {
			if v, ok := p.TypesInfo.Uses[id].(*types.Var); ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
				q := v.Pkg().Path() + "." + v.Name()
				users[q] = append(users[q], p.PkgPath)
			}
		}
	}
	var walk func(*types.Package)
	walk = func(t *types.Package) {
		if _, seen := imports[t.Path()]; seen {
			return
		}
		imports[t.Path()] = []string{}
		for _, i := range t.Imports() {
			imports[t.Path()] = append(imports[t.Path()], i.Path())
			walk(i)
		}
	}
	for _, p := range pkgs {
		if p.Types == nil || p.TypesInfo == nil {
			continue
		}
		walk(p.Types)
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				matched(p, n)
				return true
			})
		}
	}
	reaches = func(from, to string) bool {
		seen := map[string]bool{}
		var visit func(string) bool
		visit = func(p string) bool {
			if p == to {
				return true
			}
			if seen[p] {
				return false
			}
			seen[p] = true
			return slices.ContainsFunc(imports[p], visit)
		}
		return visit(from)
	}
	related = func(pkg string, o errtext.Declared) bool {
		return reaches(pkg, o.Pkg) || reaches(o.Pkg, pkg) ||
			slices.ContainsFunc(users[o.Qualified()], func(u string) bool { return reaches(u, pkg) })
	}
	mixed = func(a, b errtext.Declared) bool {
		return slices.ContainsFunc(users[a.Qualified()], func(u string) bool { return slices.Contains(users[b.Qualified()], u) })
	}
	direct = func(from, to string) bool { return slices.Contains(imports[from], to) }
	return related, mixed, reaches, direct
}

// duplicateSentinels is the duplicate sentinels of pkgs, in package
// order, each package read once though it loads again with its tests, but
// those a //gosloplint:ignore errtext:dup (or errtext) directive
// suppresses at the declaration.
func duplicateSentinels(pkgs []*packages.Package) []errtext.Duplicate {
	fset := pkgs[0].Fset
	var all []errtext.Declared
	var dirs []*ignore.Directive
	seen := map[string]bool{}
	for _, p := range pkgs {
		if seen[p.PkgPath] {
			continue
		}
		seen[p.PkgPath] = true
		for _, s := range errtext.Sentinels(fset, p.Syntax, p.TypesInfo) {
			all = append(all, errtext.Declared{Pkg: p.PkgPath, Sentinel: s})
		}
		for _, f := range p.Syntax {
			dirs = append(dirs, ignore.Parse(fset, f)...)
		}
	}
	var out []errtext.Duplicate
	related, mixed, reaches, direct := relation(pkgs)
	scanned := slices.Sorted(maps.Keys(seen))
	for _, d := range errtext.Duplicates(all, related, mixed) {
		if !slices.ContainsFunc(dirs, func(dir *ignore.Directive) bool {
			return dir.Analyzer == errtext.Analyzer.Name && dir.Covers(fset, errtext.Dup, d.Pos)
		}) {
			if d.Keep = keep(d, reaches); d.Keep == "" {
				d.Homes = homes(d, scanned, reaches, direct)
			}
			out = append(out, d)
		}
	}
	return out
}

// keep is the sentinel of d and its others to keep: the one whose package
// the other's imports, so the importer returns or wraps it with no import
// cycle (keep storage.ErrNotFound, which tsdb/record imports). "" when no
// one of them imports another's.
func keep(d errtext.Duplicate, reaches func(from, to string) bool) string {
	for _, o := range d.Others {
		switch {
		case reaches(d.Pkg, o.Pkg):
			return o.Qualified()
		case reaches(o.Pkg, d.Pkg):
			return d.Qualified()
		}
	}
	return ""
}

// maxHomes is how many packages homes names: the choice is the author's.
const maxHomes = 3

// homes is the scanned packages that d's package and each of its others'
// import themselves, up to maxHomes of them: the one they sit under in the
// tree first (internal/storage, of internal/storage/uow and
// internal/storage/dolt), then those deepest in the import graph of the
// others, as the nearest to what the siblings share (tmux, under crew, dog
// and polecat) rather than a leaf everything imports.
func homes(d errtext.Duplicate, scanned []string, reaches, direct func(from, to string) bool) []string {
	all := func(ok func(pkg string) bool) bool {
		return ok(d.Pkg) && !slices.ContainsFunc(d.Others, func(o errtext.Declared) bool { return !ok(o.Pkg) })
	}
	var out []string
	for _, p := range scanned {
		if all(func(pkg string) bool { return direct(pkg, p) }) {
			out = append(out, p)
		}
	}
	above := func(p string) int {
		if all(func(pkg string) bool { return strings.HasPrefix(pkg, p+"/") }) {
			return len(p)
		}
		return 0
	}
	below := func(p string) int {
		n := 0
		for _, q := range out {
			if q != p && reaches(p, q) {
				n++
			}
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(above(b), above(a)), cmp.Compare(below(b), below(a)))
	})
	return out[:min(len(out), maxHomes)]
}
