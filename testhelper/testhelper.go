// Package testhelper defines an Analyzer that reports must* test helpers
// which hide an error of the code under test.
//
// Reported: a must/Must function in a _test.go file that takes a *testing.T,
// *testing.B or testing.TB, returns values but no error, calls Fatal, Fatalf
// or FailNow on a testing value, and calls a function of its own module,
// outside the test files, that returns an error: no test that uses it can
// assert that function's error cases. Helpers over the standard library or
// another module (mustJSON over json.Marshal) build fixtures and are left
// alone.
package testhelper

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Analyzer reports must* test helpers that fail the test on an error of the
// code under test.
var Analyzer = &analysis.Analyzer{
	Name: "testhelper",
	Doc:  "testhelper: report must* test helpers that hide an error of the code under test\n\nReports a must/Must function in a _test.go file that takes a *testing.T, *testing.B or testing.TB, returns values but no error, calls t.Fatal, t.Fatalf or t.FailNow, and wraps a function of its own module that returns an error. Return (T, error) and check it in the test, or call the function directly with require.NoError.",
	URL:  "https://github.com/chrisrob11/gosloplint#testhelper",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, file) {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !isMust(fn.Name.Name) {
				continue
			}
			obj, ok := pass.TypesInfo.Defs[fn.Name].(*types.Func)
			if !ok {
				continue
			}
			sig := obj.Signature()
			if !takesTesting(sig.Params()) || !returnsNonError(sig.Results()) || !callsFatal(pass, fn.Body) {
				continue
			}
			wrapped := ownErrorCall(pass, fn.Body)
			if wrapped == nil {
				continue
			}
			pass.Reportf(fn.Name.Pos(), "%s fails the test on the error of %s, so no test can assert %s's error cases: return (T, error) and check it in the test, or call %s directly with require.NoError",
				fn.Name.Name, wrapped.Name(), wrapped.Name(), wrapped.Name())
		}
	}
	return nil, nil
}

// isMust reports whether name is mustX or MustX. No Test, Benchmark, Fuzz or
// Example function starts that way.
func isMust(name string) bool {
	return strings.HasPrefix(name, "must") || strings.HasPrefix(name, "Must")
}

// takesTesting reports whether a parameter is *testing.T, *testing.B or
// testing.TB.
func takesTesting(params *types.Tuple) bool {
	for p := range params.Variables() {
		switch name, isPtr := testapi.TestingName(p.Type()); {
		case isPtr && (name == "T" || name == "B"), !isPtr && name == "TB":
			return true
		}
	}
	return false
}

// returnsNonError reports whether there is at least one result and none is
// an error.
func returnsNonError(results *types.Tuple) bool {
	return results.Len() > 0 && !returnsError(results)
}

// ownErrorCall returns the first function body calls that returns an error
// and is code under test: declared in this module, outside its test files.
// A call through a func value names no function and is passed over.
// underTest reports whether pkg is the package pass tests: its own, or, for
// an external test package, the one it is named after. A sibling package of
// the module is tested where it lives, so a helper over it builds a fixture.
func underTest(pass *analysis.Pass, pkg *types.Package) bool {
	return pkg != nil && pkg.Path() == strings.TrimSuffix(pass.Pkg.Path(), "_test")
}

func ownErrorCall(pass *analysis.Pass, body *ast.BlockStmt) *types.Func {
	var found *types.Func
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found != nil {
			return found == nil
		}
		fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
		if ok && returnsError(fn.Signature().Results()) && underTest(pass, fn.Pkg()) && !inTestFile(pass, fn) {
			found = fn
		}
		return found == nil
	})
	return found
}

// inTestFile reports whether fn is declared in a _test.go file of this
// package: a test helper, not code under test.
func inTestFile(pass *analysis.Pass, fn *types.Func) bool {
	return fn.Pkg() == pass.Pkg && strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go")
}

func returnsError(results *types.Tuple) bool {
	errType := types.Universe.Lookup("error").Type()
	for r := range results.Variables() {
		if types.Identical(r.Type(), errType) {
			return true
		}
	}
	return false
}

// callsFatal reports whether body calls Fatal, Fatalf or FailNow on a value
// from package testing.
func callsFatal(pass *analysis.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		found = testapi.IsTestingMethod(pass.TypesInfo, call, "Fatal", "Fatalf", "FailNow")
		return !found
	})
	return found
}
