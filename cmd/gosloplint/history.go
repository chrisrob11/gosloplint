package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/tabwriter"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/gitlog"
	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

const historyUsage = `usage: gosloplint exp history [flags]

Experimental: output and flags may change between minor versions.

Reads the git history of the module holding the working directory over a
window (-since, at -rev, merges skipped) and maps each changed .go file to
its package; generated files, testdata and files of no package are left
out, and a commit touching more than -max-packages packages is skipped as
noise. Test files count unless -tests=false; a test gated by a build tag
is seen only with that tag in -tags. It prints two reports, as tables or
with -json as one object:

Change coupling: for each package pair, the commits changing both
(support) and the confidence each way, P(B changes | A changes). A pair
with at least -min-support commits and a confidence of at least
-min-confidence either way is labelled by how the two are linked: direct
(one imports the other), indirect (through a chain of imports), test (a
test of one imports the other) or generates (a generated file of one
names the other as its generator). A pair with no link is hidden
coupling; those are sorted by support times the larger confidence, and
the linked pairs follow as a shorter table.

Relative churn: for each package changed in the window, its churned lines
(added plus deleted) over its lines now (M1), and its files changed over
its files now (M2), after Nagappan and Ball.

It is a report: there is no baseline, and it exits 0 unless it fails.
Flags:
`

// pairRow is one coupled package pair of the history report.
type pairRow struct {
	A          string  `json:"a"`
	B          string  `json:"b"`
	Support    int     `json:"support"`
	Confidence float64 `json:"confidence_ab"`
	Reverse    float64 `json:"confidence_ba"`
	// Import is "direct" when one imports the other, "indirect" when one
	// reaches the other through a chain of imports, "test" when only a
	// test of one imports the other, "generates" when one is the generator
	// named by a generated file of the other, and "" when none holds:
	// hidden coupling.
	Import string `json:"import"`
}

// importLink is how one of a and b depends on the other, for
// pairRow.Import; generates[p][q] says p's generated files name q.
func importLink(g *importgraph.Graph, generates map[string]map[string]bool, a, b string) string {
	switch {
	case slices.Contains(g.Imports(a), b) || slices.Contains(g.Imports(b), a):
		return "direct"
	case g.DependsOn(a, b) || g.DependsOn(b, a):
		return "indirect"
	case g.TestImports(a, b) || g.TestImports(b, a):
		return "test"
	case generates[a][b] || generates[b][a]:
		return "generates"
	}
	return ""
}

// score orders pairs: support times the larger confidence.
func (r pairRow) score() float64 {
	return float64(r.Support) * max(r.Confidence, r.Reverse)
}

// churnRow is one package's relative churn over the window.
type churnRow struct {
	Package      string  `json:"package"`
	Churned      int     `json:"churned_lines"`
	Lines        int     `json:"lines"`
	FilesChurned int     `json:"files_churned"`
	Files        int     `json:"files"`
	M1           float64 `json:"m1"`
	M2           float64 `json:"m2"`
}

// historyReport is the whole report, the -json output.
type historyReport struct {
	Rev     string     `json:"rev"`
	Since   string     `json:"since"`
	Commits int        `json:"commits"`
	Skipped int        `json:"skipped_large"`
	Pairs   []pairRow  `json:"pairs"`
	Churn   []churnRow `json:"churn"`
}

// historyOptions are the flags of exp history that shape the report.
type historyOptions struct {
	maxPackages   int
	minSupport    int
	minConfidence float64
	// tests counts changes to _test.go files.
	tests bool
}

// runHistory is `gosloplint exp history`.
func runHistory(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("exp history", historyUsage, stderr)
	tags := fs.String("tags", "", "build tags to load the module with, comma separated")
	since := fs.String("since", "180 days ago", "read commits after this date, in any form git's --since takes")
	rev := fs.String("rev", "HEAD", "the revision whose history is read")
	var opts historyOptions
	fs.IntVar(&opts.maxPackages, "max-packages", 15, "skip a commit touching more than this many packages")
	fs.IntVar(&opts.minSupport, "min-support", 5, "report a pair changed together in at least this many commits")
	fs.Float64Var(&opts.minConfidence, "min-confidence", 0.5, "report a pair whose confidence either way is at least this")
	fs.BoolVar(&opts.tests, "tests", true, "count changes to _test.go files; -tests=false reads production files only")
	top := fs.Int("top", 20, "rows per table; the imported pairs get half; 0 prints all (-json always prints all)")
	asJSON := fs.Bool("json", false, "print the report as one JSON object")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		return fail(fmt.Errorf("takes no arguments, got %q", fs.Args()))
	}
	root, err := moduleRoot()
	if err != nil {
		return fail(err)
	}
	pkgs, err := loadModule(packages.NeedName|packages.NeedFiles|packages.NeedImports, true, *tags)
	if err != nil {
		return fail(err)
	}
	commits, err := gitlog.Log(root, gitlog.Options{Rev: *rev, Since: *since})
	if err != nil {
		return fail(err)
	}
	rep := history(root, pkgs, commits, opts)
	rep.Rev, rep.Since = *rev, *since
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(rep)
	} else {
		_, err = io.WriteString(stdout, historyText(rep, *top, opts))
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

// history builds the report from commits, their paths relative to root,
// the directory of pkgs.
func history(root string, pkgs []*packages.Package, commits []gitlog.Commit, opts historyOptions) historyReport {
	g := importgraph.New(pkgs)
	dirs := map[string]string{}
	for _, p := range pkgs {
		path := strings.TrimSuffix(p.PkgPath, "_test")
		if _, seen := dirs[path]; len(p.GoFiles) > 0 && (!seen || p.ID == p.PkgPath) {
			dirs[path] = filepath.Dir(p.GoFiles[0])
		}
	}
	gen := map[string]bool{}
	generates := map[string]map[string]bool{}
	pkgOf := func(file string) (string, bool) {
		if !strings.HasSuffix(file, ".go") || !opts.tests && strings.HasSuffix(file, "_test.go") {
			return "", false
		}
		abs := filepath.Join(root, filepath.FromSlash(file))
		isGen, seen := gen[abs]
		if !seen {
			var by string
			by, isGen = generatedFile(abs)
			gen[abs] = isGen
			noteGenerator(g, generates, root, abs, by)
		}
		if isGen {
			return "", false
		}
		return g.PackageOf(abs)
	}

	var rep historyReport
	var sets [][]string
	churned := map[string]int{}
	files := map[string]map[string]bool{}
	for _, c := range commits {
		lines := map[string]int{}
		touched := map[string][]string{}
		for _, f := range c.Files {
			p, ok := pkgOf(f.File)
			if !ok {
				continue
			}
			lines[p] += f.Additions + f.Deletions
			touched[p] = append(touched[p], filepath.Join(root, filepath.FromSlash(f.File)))
		}
		if len(lines) == 0 {
			continue
		}
		rep.Commits++
		if len(lines) > opts.maxPackages {
			rep.Skipped++
			continue
		}
		set := make([]string, 0, len(lines))
		for p, n := range lines {
			set = append(set, p)
			churned[p] += n
			if files[p] == nil {
				files[p] = map[string]bool{}
			}
			for _, f := range touched[p] {
				files[p][f] = true
			}
		}
		slices.Sort(set)
		sets = append(sets, set)
	}

	rel := func(path string) string {
		if d, ok := dirs[path]; ok {
			if r, err := filepath.Rel(root, d); err == nil {
				return filepath.ToSlash(r)
			}
		}
		return path
	}
	cc := gitlog.BuildCoChange(sets)
	cc.Prune(opts.minSupport)
	rep.Pairs = []pairRow{}
	for _, p := range cc.Pairs() {
		r := pairRow{
			Support: p.Support, Confidence: cc.Confidence(p.A, p.B), Reverse: cc.Confidence(p.B, p.A),
		}
		if max(r.Confidence, r.Reverse) < opts.minConfidence {
			continue
		}
		r.Import = importLink(g, generates, p.A, p.B)
		r.A, r.B = rel(p.A), rel(p.B)
		rep.Pairs = append(rep.Pairs, r)
	}
	slices.SortFunc(rep.Pairs, func(x, y pairRow) int {
		return cmp.Or(cmp.Compare(y.score(), x.score()), cmp.Compare(y.Support, x.Support),
			strings.Compare(x.A, y.A), strings.Compare(x.B, y.B))
	})

	rep.Churn = []churnRow{}
	for p, n := range churned {
		r := churnRow{Package: rel(p), Churned: n}
		if d, ok := dirs[p]; ok {
			r.Lines, r.Files = packageSize(d, opts.tests)
		}
		for f := range files[p] {
			if _, err := os.Stat(f); err == nil {
				r.FilesChurned++
			}
		}
		if r.Lines > 0 {
			r.M1 = float64(r.Churned) / float64(r.Lines)
		}
		if r.Files > 0 {
			r.M2 = float64(r.FilesChurned) / float64(r.Files)
		}
		rep.Churn = append(rep.Churn, r)
	}
	slices.SortFunc(rep.Churn, func(x, y churnRow) int {
		return cmp.Or(cmp.Compare(y.M1, x.M1), cmp.Compare(y.M2, x.M2), strings.Compare(x.Package, y.Package))
	})
	return rep
}

// generatedRE is the line that marks a generated Go file, per
// https://go.dev/s/generatedcode.
var generatedRE = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// generatedFile reports whether the Go file at path carries the generated
// marker before its package clause, and the first word after "Code
// generated by" in it, the generator; a file that cannot be read, such as
// one deleted since, is not generated.
func generatedFile(path string) (by string, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "package ") {
			return "", false
		}
		if generatedRE.MatchString(line) {
			if rest, found := strings.CutPrefix(line, "// Code generated by "); found {
				by, _, _ = strings.Cut(rest, " ")
			}
			return strings.TrimRight(by, ".,;:"), true
		}
	}
	return "", false
}

// noteGenerator records in generates that the package of file, a
// generated file, is written by the module package in directory by,
// relative to root; a generator outside the module, such as protoc-gen-go,
// records nothing.
func noteGenerator(g *importgraph.Graph, generates map[string]map[string]bool, root, file, by string) {
	if by == "" || filepath.IsAbs(by) {
		return
	}
	to, ok := g.PackageOf(file)
	if !ok {
		return
	}
	from, ok := g.PackageOf(filepath.Join(root, filepath.FromSlash(by), "main.go"))
	if !ok || from == to {
		return
	}
	if generates[to] == nil {
		generates[to] = map[string]bool{}
	}
	generates[to][from] = true
}

// packageSize is the lines and the files of the Go files directly in dir
// that are not generated, test files only when tests is set.
func packageSize(dir string, tests bool) (lines, files int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || !tests && strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if _, isGen := generatedFile(path); isGen {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		files++
		lines += bytes.Count(data, []byte("\n"))
	}
	return lines, files
}

// historyText is rep as text tables, top rows each (0: all).
func historyText(rep historyReport, top int, opts historyOptions) string {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "%d commits changing the module's packages since %s at %s; %d skipped touching more than %d packages\n",
		rep.Commits, rep.Since, rep.Rev, rep.Skipped, opts.maxPackages)
	var hidden, imported []pairRow
	for _, r := range rep.Pairs {
		if r.Import != "" {
			imported = append(imported, r)
		} else {
			hidden = append(hidden, r)
		}
	}
	pairTable := func(title string, rows []pairRow, n int) {
		_, _ = fmt.Fprintf(&b, "\n%s: %d pairs (support >= %d, confidence >= %.2f)\n", title, len(rows), opts.minSupport, opts.minConfidence)
		if len(rows) == 0 {
			return
		}
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(w, "a\tb\tsupport\tP(b|a)\tP(a|b)\timport")
		for _, r := range limit(rows, n) {
			_, _ = fmt.Fprintf(w, "%s\t%s\t%d\t%.2f\t%.2f\t%s\n", r.A, r.B, r.Support, r.Confidence, r.Reverse, r.Import)
		}
		_ = w.Flush()
	}
	pairTable("hidden coupling, no import, test import or generator between them", hidden, top)
	pairTable("coupled pairs one of which imports, tests with or generates the other", imported, (top+1)/2)

	_, _ = fmt.Fprintf(&b, "\nrelative churn: %d packages\n", len(rep.Churn))
	if len(rep.Churn) > 0 {
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(w, "package\tchurned\tlines\tM1\tfiles\tM2")
		for _, r := range limit(rep.Churn, top) {
			_, _ = fmt.Fprintf(w, "%s\t%d\t%d\t%.2f\t%d/%d\t%.2f\n", r.Package, r.Churned, r.Lines, r.M1, r.FilesChurned, r.Files, r.M2)
		}
		_ = w.Flush()
	}
	return b.String()
}

// limit is the first n of rows, all of them when n is 0.
func limit[T any](rows []T, n int) []T {
	if n > 0 && n < len(rows) {
		return rows[:n]
	}
	return rows
}
