package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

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
	for _, d := range errtext.Duplicates(all) {
		if !slices.ContainsFunc(dirs, func(dir *ignore.Directive) bool {
			return dir.Analyzer == errtext.Analyzer.Name && dir.Covers(fset, errtext.Dup, d.Pos)
		}) {
			out = append(out, d)
		}
	}
	return out
}
