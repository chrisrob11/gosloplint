// Package xtestimport defines an Analyzer that reports an external test
// package (package foo_test) that does not import foo, the package under
// test.
//
// One that no longer imports its package is a leftover from a refactor. It
// still compiles, but it misleads readers and breaks tools that bridge
// external tests through that import (gobco's condition coverage).
//
// Reported: every file of an external test package, at its package clause,
// when the directory holds the package under test and no file of the
// external test package imports it.
//
// Not reported:
//   - an external test package any of whose files imports the package under
//     test, under any name, including a dot import and a blank import. A
//     second file that does not import it, such as a TestMain file, is part
//     of a package that does, and is not a leftover;
//   - a directory with only external test files, or whose non-test files are
//     all excluded by build constraints, where there is no package to import;
//   - internal test files (package foo in foo_test.go);
//   - one importing a package that imports foo: in package foo, its tests
//     would make an import cycle.
package xtestimport

import (
	"go/ast"
	"go/build"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports an external test package that does not import the
// package under test.
var Analyzer = &analysis.Analyzer{
	Name: "xtestimport",
	Doc:  "xtestimport: report an external test package that does not import the package under test\n\nA package foo_test none of whose files imports foo is a leftover from a refactor: it misleads readers and breaks tools that bridge external tests through that import. Move its tests into package foo, or delete them.",
	URL:  "https://github.com/chrisrob11/gosloplint#xtestimport",
	Run:  run,
}

const suffix = "_test"

func run(pass *analysis.Pass) (any, error) {
	// go/analysis presents an external test package as its own package,
	// whose path is the path of the package under test plus _test.
	path, isX := strings.CutSuffix(pass.Pkg.Path(), suffix)
	name, isXName := strings.CutSuffix(pass.Pkg.Name(), suffix)
	if !isX || !isXName || len(pass.Files) == 0 {
		return nil, nil
	}
	for _, file := range pass.Files {
		if imports(file, path) {
			return nil, nil
		}
	}
	if reaches(pass.Pkg.Imports(), path, map[string]bool{}) {
		return nil, nil
	}
	dir := filepath.Dir(pass.Fset.File(pass.Files[0].Pos()).Name())
	if !hasPackage(dir, name) {
		return nil, nil
	}
	for _, file := range pass.Files {
		pass.Reportf(file.Name.Pos(), "package %s does not import %s, the package under test: it is a leftover from a refactor. Move its tests into package %s, or delete them", pass.Pkg.Name(), path, name)
	}
	return nil, nil
}

// reaches reports whether a package of pkgs is path or imports it.
func reaches(pkgs []*types.Package, path string, seen map[string]bool) bool {
	for _, p := range pkgs {
		if p.Path() == path {
			return true
		}
		if !seen[p.Path()] {
			seen[p.Path()] = true
			if reaches(p.Imports(), path, seen) {
				return true
			}
		}
	}
	return false
}

// imports reports whether file imports path, under any name.
func imports(file *ast.File, path string) bool {
	for _, spec := range file.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err == nil && p == path {
			return true
		}
	}
	return false
}

// hasPackage reports whether dir holds non-test Go files of package name
// that the go command would build, so the external test package could
// import it. go/build names a directory of only test files for its test
// package too, so the name alone does not say non-test files exist.
func hasPackage(dir, name string) bool {
	bp, err := build.ImportDir(dir, 0)
	return err == nil && bp.Name == name && len(bp.GoFiles)+len(bp.CgoFiles) > 0
}
