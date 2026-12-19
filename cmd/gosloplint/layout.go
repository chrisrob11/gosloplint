package main

import (
	"bytes"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/version"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
	modpath "golang.org/x/mod/module"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint"
	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/ignore"
	"github.com/chrisrob11/gosloplint/internal/importgraph"
	"github.com/chrisrob11/gosloplint/internal/listflag"
	"github.com/chrisrob11/gosloplint/internal/modrel"
	"github.com/chrisrob11/gosloplint/internal/pkgpattern"
)

// The checks of `gosloplint layout`, which a //gosloplint:ignore directive
// and the baseline name as layout:<check>. A finding about a layout
// directive itself is of the check ignore.
const (
	layoutName        = "layout"
	oneImporterCheck  = "oneimporter"
	tinyModuleCheck   = "tinymodule"
	staleReplaceCheck = "stalereplace"
)

const layoutUsage = `usage: gosloplint layout [flags] [packages]

Reports packages and modules that should not exist on their own, across every
module whose go.mod is at or below the working directory (or the -modules
directories):

	oneimporter   a package whose only importer is one package of another module
	tinymodule    a module of one package, or of fewer than -min-lines lines,
	              versioned apart from its neighbours for no dependency of its own
	stalereplace  a replace of a module outside the module's module graph

-consumers names the modules of the apps using the scanned ones: their imports
count as importers, and nothing of theirs is reported. An ignore directive the
run without -consumers needs is not reported stale with them. The packages named
(default all) limit what is reported, as directories (./x/...) or import paths
(example.com/m/...); every module is still read for importers. With -baseline,
a package or module is held to its layout:<check> counts. It exits 1 on
findings, 0 when clean and 2 on an error. Flags:
`

// layoutConfig is what `gosloplint layout` reads and reports, set by its
// flags and by gosloplint baseline's -layout. flags.
type layoutConfig struct {
	modules, consumers []string
	minLines           int
	sameModule         bool
}

// bindLayoutFlags binds cfg to fs, each flag name prefixed with prefix.
func bindLayoutFlags(fs *flag.FlagSet, prefix string, cfg *layoutConfig) {
	fs.Var(listflag.List{Items: &cfg.modules}, prefix+"modules", "directories whose go.mod files, at any depth, are the modules scanned, comma separated (default: the working directory)")
	fs.Var(listflag.List{Items: &cfg.consumers}, prefix+"consumers", "directories whose go.mod files, at any depth, are modules consuming the scanned ones, comma separated: their imports count as importers, and nothing of theirs is reported")
	fs.IntVar(&cfg.minLines, prefix+"min-lines", 1000, "report a module of several packages with fewer lines of non-test, non-generated Go than this")
	fs.BoolVar(&cfg.sameModule, prefix+"same-module", false, "also report a package whose only importer is in its own module")
}

// runLayout is `gosloplint layout`.
func runLayout(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand(layoutName, layoutUsage, stderr)
	var cfg layoutConfig
	bindLayoutFlags(fs, "", &cfg)
	file := fs.String("baseline", "", "a file written by gosloplint baseline: report a package's or module's findings of a check only once they outnumber its layout:<check> count")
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
	found, err := findLayout(cfg, fs.Args(), func(w string) { _, _ = fmt.Fprintf(stderr, "gosloplint layout: %s\n", w) })
	if err != nil {
		return fail(err)
	}
	owners, keys := make([]string, len(found)), make([]string, len(found))
	for i, f := range found {
		owners[i], keys[i] = f.owner, layoutKey(f.check)
	}
	shown, notes := baseline.FilterAll(counts, owners, keys)
	var b strings.Builder
	reported := 0
	for i, f := range found {
		if shown[i] {
			reported++
			fmt.Fprintf(&b, "%s:%d:%d: %s: %s%s\n", rel(f.pos.Filename), f.pos.Line, f.pos.Column, f.check, f.msg, notes[i])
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

// layoutKey is the baseline key of a layout check's findings,
// layout:<check>.
func layoutKey(check string) string {
	return baseline.Key(layoutName, analysis.Diagnostic{Category: check})
}

// layoutFinding is one finding of `gosloplint layout`: owner is the import
// path of the package, or the path of the module, it is counted under.
type layoutFinding struct {
	owner, check, msg string
	pos               token.Position
}

// layoutModule is one module `gosloplint layout` reads.
type layoutModule struct {
	path, dir string
	file      *modfile.File
	tf        *token.File
	consumer  bool
	// fork is set for a third-party module a scanned go.mod swaps in for
	// upstream by a replace with its directory (see markForks).
	fork bool
	// dirs is the layout directives of its go.mod.
	dirs []*ignore.Directive
	// pkgs is its packages, by path, test variants left out; imports is
	// every import of them and of their tests.
	pkgs    []*layoutPackage
	imports map[string]bool
}

// layoutPackage is one package of a layoutModule. Its files are read only
// for a scanned module, not a consumer.
type layoutPackage struct {
	path, name, dir string
	mod             *layoutModule
	// files and lines count its non-test Go files, generated ones aside for
	// lines; clause is the package clause its findings are reported at.
	files, lines int
	clause       token.Position
	// dirs is the layout directives above its package clauses; inDoc those
	// of them in a package doc comment, the ones that cover the package.
	dirs  []*ignore.Directive
	inDoc map[*ignore.Directive]bool
	// shared is set when its package doc says code outside the scanned
	// modules uses it (see sharedDoc).
	shared bool
}

// layoutRun is the state of one run: the file set holding every position
// and the directives that suppressed a finding.
type layoutRun struct {
	fset *token.FileSet
	used map[*ignore.Directive]bool
	// held is what oneimporter holds back as the scanned modules that
	// failed to load may import it, and consumerHeld what it holds back for
	// the consumers that failed, which a run without -consumers would not.
	// skippedDirs is the directories of the scanned modules that failed.
	held, consumerHeld holds
	skippedDirs        []string
}

// holds is the modules whose packages oneimporter holds back: those of
// paths, or every module when all is set.
type holds struct {
	all   bool
	paths map[string]bool
}

// of reports whether h holds back the packages of the module path.
func (h holds) of(path string) bool {
	return h.all || h.paths[path]
}

// skippedModule is a module that failed to load, left out of the run;
// consumer is set for a module of -consumers.
type skippedModule struct {
	gomod    string
	err      error
	consumer bool
}

// findLayout reads the modules cfg names and reports the packages and
// modules patterns match (all when there are none), ordered by position. A
// module that fails to load is left out and passed to warn, with what it
// holds back, unless no scanned module loads.
func findLayout(cfg layoutConfig, patterns []string, warn func(string)) ([]layoutFinding, error) {
	if cfg.minLines < 1 {
		return nil, fmt.Errorf("-min-lines is %d, want at least 1", cfg.minLines)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	scanDirs := cfg.modules
	if len(scanDirs) == 0 {
		scanDirs = []string{"."}
	}
	scanned, err := findModules(scanDirs)
	if errors.Is(err, errNoModules) && len(cfg.modules) == 0 {
		var root string
		if root, err = moduleRoot(); err == nil {
			scanned = []string{filepath.Join(root, "go.mod")}
		}
	}
	if err != nil {
		return nil, err
	}
	var consumers []string
	if len(cfg.consumers) > 0 {
		if consumers, err = findModules(cfg.consumers); err != nil {
			return nil, err
		}
	}
	run := &layoutRun{fset: token.NewFileSet(), used: map[*ignore.Directive]bool{},
		held: holds{paths: map[string]bool{}}, consumerHeld: holds{paths: map[string]bool{}}}
	mods, all, skipped, err := run.loadAll(scanned, consumers)
	if err != nil {
		return nil, err
	}
	for _, s := range skipped {
		warn(run.holdBack(s))
	}
	markForks(mods)
	match, err := newLayoutMatcher(wd, patterns, mods)
	if err != nil {
		return nil, err
	}
	stale, err := run.staleReplaces(mods, match)
	if err != nil {
		return nil, err
	}
	graph := importgraph.New(all)
	graph.AddOtherBuilds(all)
	found := run.oneImporters(graph, mods, match, cfg.sameModule)
	found = append(found, run.tinyModules(mods, match, cfg.minLines)...)
	found = append(found, stale...)
	found = append(found, run.directiveProblems(mods, match)...)
	slices.SortStableFunc(found, func(a, b layoutFinding) int {
		return cmp.Or(strings.Compare(a.pos.Filename, b.pos.Filename), cmp.Compare(a.pos.Line, b.pos.Line), cmp.Compare(a.pos.Column, b.pos.Column))
	})
	return found, nil
}

// errNoModules is findModules' error when the directories hold no go.mod
// with a module line.
var errNoModules = errors.New("no go.mod with a module line")

// findModules is the go.mod files at or below dirs, absolute with symlinks
// resolved and sorted, skipping the directories the go command skips in
// ./... (testdata, vendor and names starting with . or _) and node_modules.
func findModules(dirs []string) ([]string, error) {
	var out []string
	for _, dir := range dirs {
		root, err := resolve(dir)
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() && path != root && (name == "testdata" || name == "vendor" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			if !d.IsDir() && name == "go.mod" {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	out = slices.DeleteFunc(out, moduleless)
	if len(out) == 0 {
		return nil, fmt.Errorf("%w at or below %s", errNoModules, strings.Join(dirs, ", "))
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// moduleless reports whether gomod parses but has no module line: such a
// go.mod, often empty, keeps its directory out of the module above it, and
// is no module itself.
func moduleless(gomod string) bool {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return false
	}
	f, err := modfile.ParseLax(gomod, data, nil)
	return err == nil && f.Module == nil
}

// holdBack records what the skipped module s may import, the modules its
// go.mod requires, so oneimporter holds their packages back, and returns
// the warning for s. A go.mod that cannot be read, or one before go 1.17
// whose requirements may be incomplete, holds back every package. A
// skipped consumer's holds are kept apart, and its directory is not one
// tinymodule counts, as a consumer that loads counts for neither.
func (r *layoutRun) holdBack(s skippedModule) string {
	h := &r.held
	if s.consumer {
		h = &r.consumerHeld
	} else {
		r.skippedDirs = append(r.skippedDirs, filepath.Dir(s.gomod))
	}
	held := "every package, as its requirements cannot be read"
	if reqs, ok := requirements(s.gomod); !ok {
		h.all = true
	} else if len(reqs) == 0 {
		held = "nothing, as it requires no module"
	} else {
		for _, p := range reqs {
			h.paths[p] = true
		}
		held = "the packages of the modules it requires: " + strings.Join(reqs, ", ")
	}
	return fmt.Sprintf("skipped %s, which failed to load (%s): oneimporter holds back %s", rel(s.gomod), firstError(s.err), held)
}

// requirements is the module paths gomod requires; false when it cannot be
// read, has no module line, or is before go 1.17 and so may not list every
// module its packages import.
func requirements(gomod string) ([]string, bool) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return nil, false
	}
	f, err := modfile.Parse(gomod, data, nil)
	if err != nil || f.Module == nil || f.Go == nil || version.Compare("go"+f.Go.Version, "go1.17") < 0 {
		return nil, false
	}
	reqs := []string{}
	for _, req := range f.Require {
		reqs = append(reqs, req.Mod.Path)
	}
	return reqs, true
}

// firstError is the first line of err that says more than a heading,
// noting how many more there are. The go command's download progress is
// left out: it comes before the cause.
func firstError(err error) string {
	var lines []string
	for l := range strings.SplitSeq(err.Error(), "\n") {
		if i := strings.Index(l, "go: downloading "); i >= 0 {
			l = l[:i]
		}
		if l = strings.TrimSpace(l); l != "" && !strings.HasSuffix(l, ":") {
			lines = append(lines, l)
		}
	}
	switch len(lines) {
	case 0:
		return err.Error()
	case 1:
		return lines[0]
	}
	return fmt.Sprintf("%s, and %d more", lines[0], len(lines)-1)
}

// resolve is dir made absolute with its symlinks resolved, so the paths
// the go command reports compare with it.
func resolve(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// loadAll loads the scanned modules, then the consumers not scanned too, a
// few at a time, as load does: the modules in that order and every package
// loaded. A module that fails to load is returned as skipped; when no
// scanned module loads, the first error, in that order, is the error.
func (r *layoutRun) loadAll(scanned, consumers []string) ([]*layoutModule, []*packages.Package, []skippedModule, error) {
	type job struct {
		gomod    string
		consumer bool
		mod      *layoutModule
		pkgs     []*packages.Package
		err      error
	}
	var jobs []*job
	for _, gomod := range scanned {
		jobs = append(jobs, &job{gomod: gomod})
	}
	for _, gomod := range consumers {
		if !slices.Contains(scanned, gomod) {
			jobs = append(jobs, &job{gomod: gomod, consumer: true})
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for _, j := range jobs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			j.mod, j.pkgs, j.err = r.load(j.gomod, j.consumer)
		})
	}
	wg.Wait()
	var mods []*layoutModule
	var all []*packages.Package
	var skipped []skippedModule
	var first error
	loaded := false
	for _, j := range jobs {
		if j.err != nil {
			if first == nil {
				first = j.err
			}
			skipped = append(skipped, skippedModule{gomod: j.gomod, err: j.err, consumer: j.consumer})
			continue
		}
		loaded = loaded || !j.consumer
		mods, all = append(mods, j.mod), append(all, j.pkgs...)
	}
	if !loaded {
		return nil, nil, nil, first
	}
	return mods, all, skipped, nil
}

// load reads the module of gomod and loads its packages with their tests,
// reading their files unless consumer is set. Any package that fails to
// load is an error. Loads of different modules may run at once.
func (r *layoutRun) load(gomod string, consumer bool) (*layoutModule, []*packages.Package, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return nil, nil, err
	}
	f, err := modfile.Parse(gomod, data, nil)
	if err != nil {
		return nil, nil, err
	}
	if f.Module == nil {
		return nil, nil, fmt.Errorf("%s: no module statement", gomod)
	}
	tf := r.fset.AddFile(gomod, -1, len(data))
	tf.SetLinesForContent(data)
	m := &layoutModule{path: f.Module.Mod.Path, dir: filepath.Dir(gomod), file: f, tf: tf, consumer: consumer, imports: map[string]bool{}}
	for _, d := range ignore.ParseMod(tf, f.Syntax) {
		if d.Analyzer == layoutName {
			m.dirs = append(m.dirs, d)
		}
	}
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports, Tests: true, Dir: m.dir}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", m.dir, err)
	}
	if err := loadErrors("the packages of "+m.dir, pkgs); err != nil {
		return nil, nil, err
	}
	for _, p := range pkgs {
		if strings.HasSuffix(p.ID, ".test") {
			continue
		}
		for path := range p.Imports {
			m.imports[path] = true
		}
		if p.ID != p.PkgPath {
			continue
		}
		lp := &layoutPackage{path: p.PkgPath, name: p.Name, mod: m, files: len(p.GoFiles), inDoc: map[*ignore.Directive]bool{}}
		if !consumer {
			if err := r.readFiles(lp, p.GoFiles); err != nil {
				return nil, nil, err
			}
		}
		m.pkgs = append(m.pkgs, lp)
	}
	slices.SortFunc(m.pkgs, func(a, b *layoutPackage) int { return strings.Compare(a.path, b.path) })
	return m, pkgs, nil
}

// readFiles counts the lines of p's non-test Go files, those generated
// aside, and reads the layout directives above their package clauses and
// the clause p's findings are reported at: that of the first file with a
// package doc comment, else of the first file.
func (r *layoutRun) readFiles(p *layoutPackage, files []string) error {
	files = slices.Sorted(slices.Values(files))
	if len(files) > 0 {
		p.dir = filepath.Dir(files[0])
	}
	var withDoc, first token.Pos
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(r.fset, name, src, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return err
		}
		if first == token.NoPos {
			first = f.Package
		}
		if f.Doc != nil && withDoc == token.NoPos {
			withDoc = f.Package
		}
		p.shared = p.shared || f.Doc != nil && sharedDoc(f.Doc.Text())
		if ast.IsGenerated(f) {
			continue
		}
		p.lines += bytes.Count(src, []byte("\n"))
		if len(src) > 0 && src[len(src)-1] != '\n' {
			p.lines++
		}
		for _, d := range ignore.Parse(r.fset, f) {
			if d.Analyzer != layoutName {
				continue
			}
			p.dirs = append(p.dirs, d)
			p.inDoc[d] = f.Doc != nil && f.Doc.Pos() <= d.Pos && d.Pos < f.Doc.End()
		}
	}
	p.clause = r.fset.Position(cmp.Or(withDoc, first))
	return nil
}

// layoutMatcher reports whether a pattern names a package or a module.
type layoutMatcher struct {
	patterns []layoutPattern
}

// layoutPattern is one pattern of a layoutMatcher: an import path pattern
// in path, or else a directory in dir, absolute with its symlinks
// resolved, with below set when it ends in /... for those below it too.
type layoutPattern struct {
	path, dir string
	below     bool
}

// newLayoutMatcher is the matcher of patterns, relative to wd; an error
// when patterns match no package or module of the scanned modules in mods.
// A pattern starting with . or / is a directory, ending in /... for those
// below it too; any other is an import path pattern.
func newLayoutMatcher(wd string, patterns []string, mods []*layoutModule) (layoutMatcher, error) {
	var m layoutMatcher
	if len(patterns) == 0 {
		return m, nil
	}
	resolved, err := resolve(wd)
	if err != nil {
		return layoutMatcher{}, err
	}
	for _, p := range patterns {
		if !strings.HasPrefix(p, ".") && !filepath.IsAbs(p) {
			m.patterns = append(m.patterns, layoutPattern{path: p})
			continue
		}
		base, below := strings.CutSuffix(filepath.ToSlash(p), "/...")
		if base == "..." {
			base, below = ".", true
		}
		if !filepath.IsAbs(base) {
			base = filepath.Join(resolved, base)
		}
		if target, err := filepath.EvalSymlinks(base); err == nil {
			base = target
		}
		m.patterns = append(m.patterns, layoutPattern{dir: base, below: below})
	}
	for _, mod := range mods {
		if mod.consumer {
			continue
		}
		if m.matches(mod.dir, mod.path) {
			return m, nil
		}
		for _, p := range mod.pkgs {
			if p.dir != "" && m.matches(p.dir, p.path) {
				return m, nil
			}
		}
	}
	return layoutMatcher{}, fmt.Errorf("no package or module matches %s", strings.Join(patterns, " "))
}

// matches reports whether a pattern names the package or module at dir
// with the import or module path path; every one does when there are no
// patterns.
func (m layoutMatcher) matches(dir, path string) bool {
	if len(m.patterns) == 0 {
		return true
	}
	for _, p := range m.patterns {
		if p.dir == "" {
			if pkgpattern.Match(p.path, path) {
				return true
			}
			continue
		}
		if dir == p.dir || p.below && strings.HasPrefix(dir, p.dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// oneImporters is the oneimporter findings: each package of a scanned
// module, neither main nor internal nor generated alone (its generator
// places it, as protoc does a gateway beside its .pb.go), that one package
// imports, from its
// code or tests, of another scanned module (or its own, with sameModule).
// A consumer's importer counts; a package only a consumer imports is an
// entry point. A directive is used when the run without consumers would
// report the package, so -consumers never makes one stale.
func (r *layoutRun) oneImporters(g *importgraph.Graph, mods []*layoutModule, match layoutMatcher, sameModule bool) []layoutFinding {
	byPath := map[string]*layoutPackage{}
	for _, m := range mods {
		for _, p := range m.pkgs {
			byPath[p.path] = p
		}
	}
	var out []layoutFinding
	for _, m := range mods {
		if m.consumer || m.fork || r.held.of(m.path) {
			continue
		}
		for _, p := range m.pkgs {
			if p.lines == 0 || p.name == "main" || isInternal(p.path) || p.shared || isTestKit(p.name) || !match.matches(p.dir, p.path) {
				continue
			}
			code := g.Importers(p.path)
			importers := slices.Compact(slices.Sorted(slices.Values(append(code, g.TestImporters(p.path)...))))
			scanned := slices.DeleteFunc(slices.Clone(importers), func(path string) bool {
				q := byPath[path]
				return q != nil && q.mod.consumer
			})
			if len(scanned) != 1 {
				continue
			}
			q := byPath[scanned[0]]
			if q == nil || q.mod == m && !sameModule || r.docIgnores(p, oneImporterCheck) {
				continue
			}
			if len(importers) != 1 || r.consumerHeld.of(m.path) || q.mod != m && (len(code) == 0 || p.path == m.path && released(m, q.mod)) || documented(p) {
				continue
			}
			out = append(out, layoutFinding{owner: p.path, check: oneImporterCheck, msg: oneImporterMessage(p, q, len(code) == 0), pos: p.clause})
		}
	}
	return out
}

// oneImporterMessage is the oneimporter message for p, whose only importer
// is q, or only q's tests when testOnly is set: code only tests use
// belongs in their _test.go files, not in q's build. Only a package of q's
// own module is reported test-only: a package of another module that only
// tests here import is that module's API, tested here for its users. A
// package of another module is released with it, so code this scan cannot
// see may import it, and moving it breaks that code: the message says so,
// and where the module's path names a later major version, to keep it.
func oneImporterMessage(p, q *layoutPackage, testOnly bool) string {
	if testOnly {
		return fmt.Sprintf("%s is imported only by the tests of %s: move it into that package's _test.go files, or below it as internal/", p.path, q.path)
	}
	fix := "fold it into that package, or move it below it as internal/"
	if q.mod == p.mod {
		return fmt.Sprintf("%s is imported only by %s: %s", p.path, q.path, fix)
	}
	if laterMajor(p.mod.path) {
		return fmt.Sprintf("%s is imported only by %s, of module %s, as far as this scan sees, but module %s is released at major version 2 or later, "+
			"so its packages are public API whose other users a scan cannot see: keep it, and say in its package doc that it \"is public API\", or who uses it "+
			"(\"also used by ...\"); to drop it, mark it Deprecated: now and remove it in the next major version, when you can %s",
			p.path, q.path, q.mod.path, p.mod.path, fix)
	}
	return fmt.Sprintf("%s is imported only by %s, of module %s, as far as this scan sees: if code outside these modules imports it, keep it "+
		"and name that code in its package doc (\"also used by ...\"); if none does, %s, so module %s stops releasing a package only another module uses",
		p.path, q.path, q.mod.path, fix, p.mod.path)
}

// laterMajor reports whether module path names major version 2 or later,
// which it does so that importers of the one before keep working.
func laterMajor(path string) bool {
	_, major, ok := modpath.SplitPathVersion(path)
	return ok && major != ""
}

// released reports whether module m is released for users outside the
// repository, so joining target would change its import path for them: it
// has its own LICENSE, Example tests at its root, or a path of another
// owner than target (a vanity path, tuios.dev/acp beside
// github.com/acme/tuios). A README alone is no sign of that: modules only
// their repository uses have one too.
func released(m, target *layoutModule) bool {
	return pathRoot(m.path) != pathRoot(target.path) || hasFile(m.dir, "license") || hasExamples(m.dir)
}

// documented reports whether package p is documented for users who import
// it: it has its own README, LICENSE or Example tests, or its module's
// README names it. What its module holds beside it says nothing about p.
func documented(p *layoutPackage) bool {
	if p.dir == "" || p.dir == p.mod.dir {
		return false
	}
	return hasFile(p.dir, "readme") || hasFile(p.dir, "license") || hasExamples(p.dir) || readmeNames(p)
}

// readmeNames reports whether the README of p's module names p: by its
// import path, as `termconfig` in backquotes, or by an identifier of it,
// termconfig.Load. The bare word is not enough: proxy and client are
// English too.
func readmeNames(p *layoutPackage) bool {
	entries, err := os.ReadDir(p.mod.dir)
	if err != nil {
		return false
	}
	name, path := regexp.QuoteMeta(p.name), regexp.QuoteMeta(p.path)
	names := regexp.MustCompile("`" + name + "`|\\b" + name + `\.[A-Z]|` + path + `(?:[^\w/.-]|$)`)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(strings.ToLower(e.Name()), "readme") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(p.mod.dir, e.Name()))
		if err == nil && names.Match(src) {
			return true
		}
	}
	return false
}

// hasExamples reports whether a _test.go file of dir declares an Example
// function, which godoc shows to the package's users.
func hasExamples(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && bytes.Contains(src, []byte("\nfunc Example")) {
			return true
		}
	}
	return false
}

// isInternal reports whether path has an internal element, so only its
// parent's tree can import it.
func isInternal(path string) bool {
	return slices.Contains(strings.Split(path, "/"), "internal")
}

// sharedPhrases are what a package doc says when another repository uses
// the package: "shared with Radar Hub", "also used by the CLI repo".
var sharedPhrases = []string{"shared with", "also used by", "used by other", "used outside", "another repo", "other repo", "other module", "another module", "downstream", "is public api"}

// sharedDoc reports whether a package doc says code outside the module
// uses the package, which no scan of this repository sees.
func sharedDoc(doc string) bool {
	doc = strings.ToLower(strings.Join(strings.Fields(doc), " "))
	return slices.ContainsFunc(sharedPhrases, func(s string) bool { return strings.Contains(doc, s) })
}

// isTestKit reports whether name is a test kit's, as testing/fstest and
// net/http/httptest: a package other modules' tests import to run its
// conformance suite or fakes, whatever imports it here.
func isTestKit(name string) bool {
	return len(name) > len("test") && strings.HasSuffix(name, "test")
}

// docIgnores reports whether a layout directive in a package doc comment
// of p suppresses check, marking it used.
func (r *layoutRun) docIgnores(p *layoutPackage, check string) bool {
	for _, d := range p.dirs {
		if p.inDoc[d] && d.Reasoned() && (d.Check == "" || d.Check == check) {
			r.used[d] = true
			return true
		}
	}
	return false
}

// modIgnores reports whether a layout directive of m's go.mod suppresses
// check at pos, marking it used.
func (r *layoutRun) modIgnores(m *layoutModule, check string, pos token.Pos) bool {
	for _, d := range m.dirs {
		if d.Covers(r.fset, check, pos) {
			r.used[d] = true
			return true
		}
	}
	return false
}

// tinyModules is the tinymodule findings: each scanned module, when
// another was scanned too, with a path the go command can fetch and a
// package another module could import, that holds one package or fewer
// than minLines lines, and requires no module that the neighbour it would
// join does not (a module isolating a dependency has a reason to stand
// apart). A fork swapped in by a replace and a library released on its own
// are left alone.
func (r *layoutRun) tinyModules(mods []*layoutModule, match layoutMatcher, minLines int) []layoutFinding {
	var scanned []*layoutModule
	for _, m := range mods {
		if !m.consumer && !m.fork {
			scanned = append(scanned, m)
		}
	}
	if len(scanned) < 2 {
		return nil
	}
	var out []layoutFinding
	for _, m := range scanned {
		if !match.matches(m.dir, m.path) || !fetchable(m.path) {
			continue
		}
		target := neighbour(m, scanned)
		pkgs, lines, importable := 0, 0, false
		for _, p := range m.pkgs {
			if p.files > 0 {
				pkgs++
				lines += p.lines
				importable = importable || p.name != "main" && !isInternal(p.path)
			}
		}
		if !importable || pkgs > 1 && lines >= minLines || isolates(m, target) || encloses(m, scanned) || r.enclosesSkipped(m) || released(m, target) {
			continue
		}
		pos := m.pos(m.file.Module.Syntax)
		if r.modIgnores(m, tinyModuleCheck, pos) {
			continue
		}
		size := fmt.Sprintf("one package of %d lines", lines)
		if pkgs > 1 {
			size = fmt.Sprintf("%d packages of %d lines in all, under -min-lines %d", pkgs, lines, minLines)
		}
		join := fmt.Sprintf("make it a package of module %s, which already requires every module it requires,", target.path)
		if !slices.ContainsFunc(m.file.Require, func(req *modfile.Require) bool { return !req.Indirect }) {
			join = fmt.Sprintf("make it a package of module %s", target.path)
		}
		out = append(out, layoutFinding{owner: m.path, check: tinyModuleCheck, pos: r.fset.Position(pos),
			msg: fmt.Sprintf("module %s is %s: %s rather than versioning and releasing it apart", m.path, size, join)})
	}
	return out
}

// fetchable reports whether the go command could fetch the module path:
// its first element is a domain, and not one reserved for examples and
// tests (RFC 2606, RFC 6761), as example.com/m and m.test/x are.
func fetchable(path string) bool {
	if modpath.CheckPath(path) != nil {
		return false
	}
	host, _, _ := strings.Cut(strings.ToLower(path), "/")
	for _, reserved := range []string{"example.com", "example.net", "example.org"} {
		if host == reserved || strings.HasSuffix(host, "."+reserved) {
			return false
		}
	}
	switch host[strings.LastIndex(host, ".")+1:] {
	case "example", "test", "invalid", "localhost", "local", "internal":
		return false
	}
	return true
}

// isolates reports whether m directly requires a module that target, the
// module it would join, does not require and is not: a dependency merging
// would add to target's build, be it another scanned module (ui/chart
// requires plot, which ui does not).
func isolates(m, target *layoutModule) bool {
	return slices.ContainsFunc(m.file.Require, func(req *modfile.Require) bool {
		return !req.Indirect && req.Mod.Path != target.path && !requires(target, req.Mod.Path)
	})
}

// requires reports whether m's go.mod requires path, directly or not.
func requires(m *layoutModule, path string) bool {
	return slices.ContainsFunc(m.file.Require, func(req *modfile.Require) bool { return req.Mod.Path == path })
}

// hasFile reports whether dir holds a file whose name, case aside, starts
// with prefix: README.md, LICENSE.
func hasFile(dir, prefix string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), prefix)
	})
}

// codeHosts are the hosts whose second path element is the owner, so two
// modules of different owners there are different projects.
var codeHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "codeberg.org"}

// pathRoot is the part of a module path that names its owner: the host,
// with the owner on a code host (github.com/acme).
func pathRoot(path string) string {
	elems := strings.Split(path, "/")
	n := 1
	if slices.Contains(codeHosts, elems[0]) {
		n = 2
	}
	return strings.Join(elems[:min(n, len(elems))], "/")
}

// markForks marks each scanned module that a loaded go.mod replaces with
// its directory and whose owner (pathRoot) is no other scanned module's: a
// fork of a third-party module, as third_party/clipboard for
// github.com/atotto/clipboard. Its dependencies import it by the upstream
// path, so folding it into a module of the repository breaks them.
func markForks(mods []*layoutModule) {
	for _, m := range mods {
		if m.consumer || slices.ContainsFunc(mods, func(s *layoutModule) bool {
			return s != m && !s.consumer && pathRoot(s.path) == pathRoot(m.path)
		}) {
			continue
		}
		for _, r := range mods {
			for _, rep := range r.file.Replace {
				dir := rep.New.Path
				if rep.Old.Path != m.path || !modfile.IsDirectoryPath(dir) {
					continue
				}
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(r.dir, dir)
				}
				m.fork = m.fork || filepath.Clean(dir) == m.dir
			}
		}
	}
}

// enclosesSkipped reports whether m's directory holds a module that failed
// to load, which encloses would have counted.
func (r *layoutRun) enclosesSkipped(m *layoutModule) bool {
	return slices.ContainsFunc(r.skippedDirs, func(dir string) bool {
		return strings.HasPrefix(dir, m.dir+string(filepath.Separator))
	})
}

// encloses reports whether m's directory holds another scanned module's:
// m is where its nested modules would go, not the one to move.
func encloses(m *layoutModule, scanned []*layoutModule) bool {
	return slices.ContainsFunc(scanned, func(s *layoutModule) bool {
		return strings.HasPrefix(s.dir, m.dir+string(filepath.Separator))
	})
}

// neighbour is the scanned module m should join: the nearest whose
// directory holds m's, else the one sharing the longest directory prefix
// with it, the one of the most lines, then by path, on a tie.
func neighbour(m *layoutModule, scanned []*layoutModule) *layoutModule {
	var best *layoutModule
	bestScore, bestLines := -1, 0
	for _, s := range scanned {
		if s == m {
			continue
		}
		score := commonPrefix(s.dir, m.dir)
		if strings.HasPrefix(m.dir, s.dir+string(filepath.Separator)) {
			score += len(m.dir) + 1
		}
		lines := 0
		for _, p := range s.pkgs {
			lines += p.lines
		}
		if score > bestScore || score == bestScore && (lines > bestLines || lines == bestLines && s.path < best.path) {
			best, bestScore, bestLines = s, score, lines
		}
	}
	return best
}

// commonPrefix is how many leading path elements a and b share.
func commonPrefix(a, b string) int {
	as, bs := strings.Split(a, string(filepath.Separator)), strings.Split(b, string(filepath.Separator))
	n := 0
	for n < len(as) && n < len(bs) && as[n] == bs[n] {
		n++
	}
	return n
}

// pos is the position in m's go.mod of the start of line.
func (m *layoutModule) pos(line *modfile.Line) token.Pos {
	return m.tf.Pos(line.Start.Byte)
}

// staleReplaces is the stalereplace findings: each replace of a scanned
// module's go.mod of a module outside its module graph, so the go command
// ignores it. A replace of a module the go.mod requires, or that a package
// of the module, its tests or a tool directive imports, is in the graph;
// only for the others is the graph listed, by go list -m all, as a module
// a dependency requires is in it too though the go.mod need not require
// it. A go.mod before go 1.17 is left alone: its require list may omit
// modules its imports need.
func (r *layoutRun) staleReplaces(mods []*layoutModule, match layoutMatcher) ([]layoutFinding, error) {
	var out []layoutFinding
	for _, m := range mods {
		f := m.file
		if m.consumer || !match.matches(m.dir, m.path) || f.Go == nil || version.Compare("go"+f.Go.Version, "go1.17") < 0 {
			continue
		}
		used := map[string]bool{}
		for _, req := range f.Require {
			used[req.Mod.Path] = true
		}
		imports := slices.Collect(maps.Keys(m.imports))
		for _, t := range f.Tool {
			imports = append(imports, t.Path)
		}
		var graph map[string]bool
		for _, rep := range f.Replace {
			old := rep.Old.Path
			if old == m.path || used[old] || slices.ContainsFunc(imports, func(path string) bool { _, ok := modrel.Dir(old, path); return ok }) {
				continue
			}
			if graph == nil {
				var err error
				if graph, err = moduleGraph(m.dir); err != nil {
					return nil, err
				}
			}
			if graph[old] {
				continue
			}
			pos := m.pos(rep.Syntax)
			if r.modIgnores(m, staleReplaceCheck, pos) {
				continue
			}
			out = append(out, layoutFinding{owner: m.path, check: staleReplaceCheck, pos: r.fset.Position(pos),
				msg: fmt.Sprintf("replace of %s, which is not in the module graph, so the go command ignores it: delete it", old)})
		}
	}
	return out, nil
}

// moduleGraph is the paths of the modules in the module graph of the
// module at dir, as go list -m all lists them. -mod=readonly lets it list
// a module with a vendor directory, which go list -m all refuses.
func moduleGraph(dir string) (map[string]bool, error) {
	cmd := exec.Command("go", "list", "-mod=readonly", "-m", "-f", "{{.Path}}", "all")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the module graph of %s: %w\n%s", dir, err, strings.TrimSpace(stderr.String()))
	}
	graph := map[string]bool{}
	for _, path := range strings.Fields(string(out)) {
		graph[path] = true
	}
	return graph, nil
}

// directiveProblems is a finding of the check ignore for each layout
// directive of a package or module reported on that cannot be trusted: no
// reason, an unknown check, one above a package clause but outside the
// package doc comment, or one that suppressed nothing.
func (r *layoutRun) directiveProblems(mods []*layoutModule, match layoutMatcher) []layoutFinding {
	known := gosloplint.Checks()
	var out []layoutFinding
	// inDoc is nil for a go.mod's directives, which have no doc comment.
	judge := func(owner string, dirs []*ignore.Directive, inDoc map[*ignore.Directive]bool) {
		for _, d := range dirs {
			msg := ignore.Problem(d, known)
			if msg == "" && inDoc != nil && !inDoc[d] {
				msg = ignore.Misplaced(d, "into the package doc comment, with no blank line between it and the package clause")
			}
			if msg == "" && !r.used[d] {
				msg = ignore.Stale(d)
			}
			if msg != "" {
				out = append(out, layoutFinding{owner: owner, check: ignore.Category, msg: msg, pos: r.fset.Position(d.Pos)})
			}
		}
	}
	for _, m := range mods {
		if m.consumer {
			continue
		}
		if match.matches(m.dir, m.path) {
			judge(m.path, m.dirs, nil)
		}
		for _, p := range m.pkgs {
			if p.dir != "" && match.matches(p.dir, p.path) {
				judge(p.path, p.dirs, p.inDoc)
			}
		}
	}
	return out
}
