// Package xtestimport defines an Analyzer that reports an external test
// package (package foo_test) that does not import foo, the package under
// test.
//
// One that does not import its package says it tests that package's API
// while nothing ties it to it. It still compiles, but it misleads readers
// and breaks tools that bridge external tests through that import (gobco's
// condition coverage).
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
//     all excluded by build constraints or declare nothing (a doc.go alone),
//     where there is no package to import;
//   - an end-to-end test that runs go build (or go run, go install) through
//     os/exec and runs the binary: it tests the program from outside, by
//     design;
//   - internal test files (package foo in foo_test.go);
//   - one importing a package that imports foo: in package foo, its tests
//     would make an import cycle.
package xtestimport

import (
	"go/ast"
	"go/build"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Analyzer reports an external test package that does not import the
// package under test.
var Analyzer = &analysis.Analyzer{
	Name: "xtestimport",
	Doc:  "xtestimport: report an external test package that does not import the package under test\n\nA package foo_test none of whose files imports foo says it tests foo's API while nothing ties it to foo: it misleads readers and breaks tools that bridge external tests through that import. Declare its files package foo, or import foo.",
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
		if imports(file, path) || buildsBinary(pass, file) {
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
		pass.Reportf(file.Name.Pos(), "package %s does not import %s, the package under test, so nothing ties it to the package it sits beside: "+
			"declare its files package %s (a test that reads the source tree or generated files works the same there), or import %s if the tests are meant to use it",
			pass.Pkg.Name(), path, name, path)
	}
	return nil, nil
}

// buildsBinary reports whether file calls exec.Command or CommandContext
// as go build, go run or go install: an end-to-end test that builds a
// program and runs it from outside.
func buildsBinary(pass *analysis.Pass, file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" || fn.Name() != "Command" && fn.Name() != "CommandContext" {
			return true
		}
		args := call.Args
		if fn.Name() == "CommandContext" && len(args) > 0 {
			args = args[1:]
		}
		if len(args) >= 2 && constString(pass, args[0]) == "go" {
			switch constString(pass, args[1]) {
			case "build", "run", "install":
				found = true
			}
		}
		return !found
	})
	return found
}

// constString is e's value when it is a string constant, else "".
func constString(pass *analysis.Pass, e ast.Expr) string {
	if tv := pass.TypesInfo.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value)
	}
	return ""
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
// that the go command would build and that declare something, so the
// external test package could import it. go/build names a directory of
// only test files for its test package too, so the name alone does not say
// non-test files exist; a doc.go alone makes a package with nothing in it,
// the home of a directory of tests.
func hasPackage(dir, name string) bool {
	bp, err := build.ImportDir(dir, 0)
	if err != nil || bp.Name != name {
		return false
	}
	for _, f := range append(bp.GoFiles, bp.CgoFiles...) {
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, f), nil, parser.SkipObjectResolution)
		if err != nil || slices.ContainsFunc(parsed.Decls, declares) {
			return true
		}
	}
	return false
}

// declares reports whether d declares something other than an import.
func declares(d ast.Decl) bool {
	gen, ok := d.(*ast.GenDecl)
	return !ok || gen.Tok != token.IMPORT
}
