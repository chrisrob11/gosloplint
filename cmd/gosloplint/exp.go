package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/tools/go/packages"
)

const expUsage = `usage: gosloplint exp <command> [flags] [args]

Experimental checks over a whole module. Their output and flags may change
between minor versions. Commands:

	cohesion  types of unrelated method groups, pass-through funcs, and layers of them
	distance  each package's distance from the main sequence, as a table
	drift     sites doing a job differently from the rest of their package
	exports   exported symbols no other package in the module uses
	sloppy    sloppy Go: error text matched, ambient clocks, stray goroutines,
	          bool parameters, orphan TODOs, test hooks in non-test code
	history   package pairs changing together with no import between them, and relative churn, from git
	rank      prefix file:line:col: findings on stdin with their package's fan-in, most depended upon first
	structure unstable dependencies, hubs, type and file cycles, and package depth, as tables
`

// runExp is `gosloplint exp`, the experimental commands.
func runExp(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, expUsage)
		return 2
	}
	switch args[0] {
	case cohesionName:
		return runCohesion(args[1:], stdout, stderr)
	case "distance":
		return runDistance(args[1:], stdout, stderr)
	case driftName:
		return runDrift(args[1:], stdout, stderr)
	case "exports":
		return runExports(args[1:], stdout, stderr)
	case sloppyName:
		return runSloppy(args[1:], stdout, stderr)
	case "history":
		return runHistory(args[1:], stdout, stderr)
	case "rank":
		return runRank(args[1:], stdin, stdout, stderr)
	case "structure":
		return runStructure(args[1:], stdout, stderr)
	}
	_, _ = fmt.Fprintf(stderr, "gosloplint exp: unknown command %q\n%s", args[0], expUsage)
	return 2
}

// loadModule loads every package of the module holding the working
// directory, with mode and the build tags, and their tests if tests is set.
// A package that fails to load is an error.
func loadModule(mode packages.LoadMode, tests bool, tags string) ([]*packages.Package, error) {
	root, err := moduleRoot()
	if err != nil {
		return nil, err
	}
	cfg := &packages.Config{Mode: mode, Tests: tests, Dir: root}
	if tags != "" {
		cfg.BuildFlags = []string{"-tags=" + tags}
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, err
	}
	if err := loadErrors("packages", pkgs); err != nil {
		return nil, err
	}
	return pkgs, nil
}

// namedPackages is the import paths of the packages patterns name, nil
// when there are no patterns, so that every package is wanted.
func namedPackages(patterns []string) (map[string]bool, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	named, err := load(packages.NeedName, false, patterns)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, p := range named {
		want[p.PkgPath] = true
	}
	return want, nil
}

// loadErrors is an error listing the errors of pkgs and of every package
// they import, headed by what was loaded; nil when there are none.
func loadErrors(what string, pkgs []*packages.Package) error {
	var errs []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			errs = append(errs, explainUndefined(e.Error()))
		}
	})
	if len(errs) == 0 {
		return nil
	}
	// One error from reading a newer Go's packages comes with hundreds:
	// say what to do instead.
	for _, e := range errs {
		if m := newerGo.FindStringSubmatch(e); m != nil {
			if msg := toolchainProblem(runtime.Version(), m[1]); msg != "" {
				return errors.New(msg)
			}
		}
	}
	return fmt.Errorf("loading %s:\n\t%s", what, strings.Join(errs, "\n\t"))
}

// moduleRoot is the directory of the go.mod at or above the working
// directory.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod at or above the working directory")
		}
		dir = parent
	}
}
