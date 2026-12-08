package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/ignore"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// The checks of `gosloplint exp sloppy`, named exp:<check> by the ignore
// directive and the baseline.
const (
	sloppyName     = "sloppy"
	errtextName    = "errtext"
	ambientName    = "ambient"
	gostrayName    = "gostray"
	boolparamName  = "boolparam"
	orphantodoName = "orphantodo"
	testhookName   = "testhook"
)

// sloppyChecks is every check of exp sloppy, in the order its usage lists
// them.
var sloppyChecks = []string{errtextName, ambientName, gostrayName, boolparamName, orphantodoName, testhookName}

const sloppyUsage = `usage: gosloplint exp sloppy [flags] [packages]

Experimental: output and flags may change between minor versions.

Reports sloppy Go, in the packages named (default: every package of the
module holding the working directory):

  errtext     an error's text matched: err.Error() given to strings.Contains,
              HasPrefix, HasSuffix, EqualFold, Index, LastIndex or Compare,
              compared with == or !=, switched on, or matched by a regexp.
  ambient     time.Now, time.Since, time.Until or a math/rand top-level func
              called in a package that elsewhere takes a clock (or a random
              source) as a parameter, field or variable, or in a package
              -ambient-pkgs names.
  gostray     a goroutine sending on an unbuffered channel its spawner made,
              when a return of the spawner leaves without receiving from it:
              the send blocks forever.
  boolparam   a func of the module with two or more bool parameters that is
              exported, or that a call passes two or more true/false
              literals; reported once, at the declaration, with its calls.
  orphantodo  a TODO, FIXME, XXX or HACK comment with no tracking reference:
              an issue #123, a URL, or a match of -todo-ref.
  testhook    a func, method, var, const or type of non-test code that only
              tests use (an exported one only in a main package, unless
              -testhook-all), or a func, method or var named ...ForTest(s|ing).

Generated files are skipped, and test files but for orphantodo and, with
-errtext-tests, errtext. It exits 1 on findings, 0 when clean and 2 on an
error. Flags:
`

// sloppyConfig is what exp sloppy reports.
type sloppyConfig struct {
	checks       []string
	errtextTests bool
	ambientPkgs  []string
	ambientAll   bool
	todoRef      string
	testhookAll  bool
}

// defaultTodoRef is the -todo-ref default: an ID such as ABC-123.
const defaultTodoRef = `\b[A-Z][A-Z0-9]+-[0-9]+\b`

// sloppyCheck binds the flags of exp sloppy to fs, each prefixed with
// prefix, and returns its check.
func sloppyCheck(fs *flag.FlagSet, prefix string) expCheck {
	cfg := &sloppyConfig{checks: slices.Clone(sloppyChecks)}
	fs.Var(listflag.List{Items: &cfg.checks}, prefix+"checks", "the checks to run, comma separated")
	fs.BoolVar(&cfg.errtextTests, prefix+"errtext-tests", false, "report errtext in test files too")
	fs.Var(listflag.List{Items: &cfg.ambientPkgs}, prefix+"ambient-pkgs", "package patterns where ambient reports every clock and random call, comma separated")
	fs.BoolVar(&cfg.ambientAll, prefix+"ambient-all", false, "report ambient in every package, not only those taking a clock or source elsewhere")
	fs.StringVar(&cfg.todoRef, prefix+"todo-ref", defaultTodoRef, "a regexp an orphantodo comment's tracking ID matches, beside an issue #123 or a URL")
	fs.BoolVar(&cfg.testhookAll, prefix+"testhook-all", false, "report testhook findings on exported symbols too, not only in main packages")
	return func(pkgs []*packages.Package, want map[string]bool) []expFinding {
		return sloppy(pkgs, *cfg, want)
	}
}

// runSloppy is `gosloplint exp sloppy`.
func runSloppy(args []string, stdout, stderr io.Writer) int {
	return runFindings(sloppyName, sloppyUsage, args, stdout, stderr, true, func(fs *flag.FlagSet) expCheck {
		return sloppyCheck(fs, "")
	})
}

// sloppy is the findings of cfg's checks in pkgs, the module's packages
// loaded with their tests, in the packages want holds (all when nil). An
// unknown check or a bad -todo-ref is a finding of its own, at no
// position, so that a typo is not a clean run.
func sloppy(pkgs []*packages.Package, cfg sloppyConfig, want map[string]bool) []expFinding {
	for _, c := range cfg.checks {
		if !slices.Contains(sloppyChecks, c) {
			return []expFinding{{check: sloppyName, msg: fmt.Sprintf("unknown check %q: the checks are %s", c, strings.Join(sloppyChecks, ", "))}}
		}
	}
	ref, err := todoRef(cfg.todoRef)
	if err != nil {
		return []expFinding{{check: sloppyName, msg: err.Error()}}
	}
	units := moduleFiles(pkgs, want)
	var out []expFinding
	on := func(c string) bool { return slices.Contains(cfg.checks, c) }
	if on(errtextName) {
		out = append(out, errText(units, cfg.errtextTests)...)
	}
	if on(ambientName) {
		out = append(out, ambient(units, cfg)...)
	}
	if on(gostrayName) {
		out = append(out, goStray(units)...)
	}
	if on(boolparamName) {
		out = append(out, boolParams(pkgs, moduleFiles(pkgs, nil), want)...)
	}
	if on(orphantodoName) {
		out = append(out, orphanTodos(units, ref)...)
	}
	if on(testhookName) {
		out = append(out, testHooks(pkgs, moduleFiles(pkgs, nil), want, cfg.testhookAll)...)
	}
	return out
}

// fileUnit is one Go file of the module, with the build of its package
// that type-checks it.
type fileUnit struct {
	pkg  *packages.Package
	file *ast.File
	path string // the package's path, without an external test's _test
	test bool   // a _test.go file
	dirs []*ignore.Directive
}

// moduleFiles is every file of pkgs once, generated files aside, in the
// packages want holds (all when nil): a package's own files from its own
// build, its _test.go files from its test builds.
func moduleFiles(pkgs []*packages.Package, want map[string]bool) []fileUnit {
	var out []fileUnit
	seen := map[string]bool{}
	for _, p := range pkgs {
		path := strings.TrimSuffix(p.PkgPath, "_test")
		if p.TypesInfo == nil || strings.HasSuffix(p.ID, ".test") || want != nil && !want[path] {
			continue
		}
		for _, f := range p.Syntax {
			name := p.Fset.Position(f.Pos()).Filename
			test := strings.HasSuffix(name, "_test.go")
			if ast.IsGenerated(f) || seen[name] || test == (p.ID == p.PkgPath) {
				continue
			}
			seen[name] = true
			out = append(out, fileUnit{p, f, path, test, ignore.Parse(p.Fset, f)})
		}
	}
	slices.SortFunc(out, func(a, b fileUnit) int {
		return strings.Compare(a.pkg.Fset.Position(a.file.Pos()).Filename, b.pkg.Fset.Position(b.file.Pos()).Filename)
	})
	return out
}

// finding is the finding of check at pos in u, or false when a directive
// suppresses it.
func (u fileUnit) finding(check string, pos token.Pos, msg string) (expFinding, bool) {
	if ignored(u.pkg.Fset, u.dirs, check, pos) {
		return expFinding{}, false
	}
	return expFinding{pkg: u.path, check: check, msg: msg, pos: u.pkg.Fset.Position(pos)}, true
}

// todoRef compiles the tracking references of orphantodo: an issue #123,
// a URL (a host with a dot followed by a path), and a match of id.
func todoRef(id string) (*regexp.Regexp, error) {
	alts := `#[0-9]+|\b[a-z0-9-]+(\.[a-z0-9-]+)+/[^\s)]+`
	if id != "" {
		if _, err := regexp.Compile(id); err != nil {
			return nil, fmt.Errorf("-todo-ref: %w", err)
		}
		alts += "|" + id
	}
	return regexp.Compile(alts)
}
