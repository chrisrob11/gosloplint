// Package testhelper defines an Analyzer that reports must* test helpers
// which hide an error of the code under test.
//
// Reported: a must/Must helper in a _test.go file that fails the test on an
// error of the package under test, when no test of the package asserts that
// function's error cases: the helper then hides the only path to them.
// Helpers over other packages build fixtures, and a helper over a function
// whose error cases a test asserts directly (calls it and checks err == nil,
// (err != nil) != wantErr, require.Error, errors.Is) is the idiomatic setup
// helper, so neither is reported. Nor is a helper whose doc says the error
// is an invariant no test can reach ("only a broken internal invariant can
// produce").
package testhelper

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Analyzer reports must* test helpers that fail the test on an error of the
// code under test.
var Analyzer = &analysis.Analyzer{
	Name: "testhelper",
	Doc:  "testhelper: report must* test helpers that hide an error of the code under test\n\nReports a must/Must function in a _test.go file that takes a *testing.T, *testing.B or testing.TB, returns values but no error, calls t.Fatal, t.Fatalf or t.FailNow, and wraps a function of the package under test that returns an error, when no test of the package asserts that function's error cases. Add a test of the function's error cases.",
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
			if !takesTesting(sig.Params()) || !returnsNonError(sig.Results()) || !callsFatal(pass, fn.Body) ||
				fn.Doc != nil && unreachable.MatchString(fn.Doc.Text()) {
				continue
			}
			wrapped := ownErrorCall(pass, fn.Body)
			if wrapped == nil || errorCasesTested(pass, wrapped) {
				continue
			}
			pass.Reportf(fn.Name.Pos(), "%s fails the test on the error of %s, and no test in this package asserts %s's error cases: add a test of %s's error cases (call it with bad input and check the error with require.Error or errors.Is); the helper can stay for setup. "+
				"If no input a test can build makes %s fail, say in the helper's doc that the error is an unreachable invariant, or return (T, error) from the helper so each caller checks it",
				fn.Name.Name, wrapped.Name(), wrapped.Name(), wrapped.Name(), wrapped.Name())
		}
	}
	return nil, nil
}

// unreachable in a helper's doc says its error cannot happen on any input
// a test builds: an invariant, unreachable, cannot fail.
var unreachable = regexp.MustCompile(`(?i)\b(invariants?|unreachable|cannot (fail|happen|error)|can't (fail|happen|error)|never (fails|errors|happens))\b`)

// errorCasesTested reports whether a function in a test file of this pass,
// other than a must helper, calls fn and checks that it fails: it compares
// the error to nil expecting one (err == nil, (err != nil) != tc.wantErr),
// or hands it, or the call, to an assertion named for errors
// (require.Error, assert.ErrorIs, errors.Is).
func errorCasesTested(pass *analysis.Pass, fn *types.Func) bool {
	for _, file := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, file) {
			continue
		}
		for _, decl := range file.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if ok && d.Body != nil && !isMust(d.Name.Name) && checksFailure(pass, d.Body, fn) {
				return true
			}
		}
	}
	return false
}

// checksFailure reports whether body checks that a call to fn fails.
func checksFailure(pass *analysis.Pass, body *ast.BlockStmt, fn *types.Func) bool {
	errs := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || !isCallTo(pass, as.Rhs[0], fn) {
			return true
		}
		if id, ok := as.Lhs[len(as.Lhs)-1].(*ast.Ident); ok && id.Name != "_" {
			errs[pass.TypesInfo.ObjectOf(id)] = true
		}
		return true
	})
	isErr := func(e ast.Expr) bool {
		if isCallTo(pass, e, fn) {
			return true
		}
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && errs[pass.TypesInfo.Uses[id]]
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			found = found || expectsError(pass, n, isErr)
		case *ast.CallExpr:
			found = found || assertsError(pass, n, isErr)
		case *ast.TypeAssertExpr:
			// err.(*UnsupportedError), or a type switch on err: the test
			// checks which error it got.
			found = found || isErr(n.X)
		}
		return !found
	})
	return found
}

// expectsError reports whether bin is err == nil, compares err != nil with a
// value such as tc.wantErr, or compares err with an error (err !=
// ErrInvalidKey, err == tc.want).
func expectsError(pass *analysis.Pass, bin *ast.BinaryExpr, isErr func(ast.Expr) bool) bool {
	if bin.Op != token.EQL && bin.Op != token.NEQ {
		return false
	}
	for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		if bin.Op == token.EQL && isErr(pair[0]) && pass.TypesInfo.Types[pair[1]].IsNil() {
			return true
		}
		if t := pass.TypesInfo.Types[pair[1]]; isErr(pair[0]) && !t.IsNil() && t.Type != nil && types.Implements(t.Type, errorType) {
			return true
		}
		inner, ok := ast.Unparen(pair[0]).(*ast.BinaryExpr)
		if ok && (isErr(inner.X) || isErr(inner.Y)) && !pass.TypesInfo.Types[pair[1]].IsNil() {
			return true
		}
	}
	return false
}

// assertsError reports whether call hands an error to an assertion that
// expects one: Error, ErrorIs, ErrorAs, ErrorContains, EqualError (testify),
// or errors.Is and errors.As. testing's own Error and Errorf only report.
func assertsError(pass *analysis.Pass, call *ast.CallExpr, isErr func(ast.Expr) bool) bool {
	callee, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || callee.Pkg() == nil || callee.Pkg().Path() == "testing" {
		return false
	}
	switch callee.Name() {
	case "Error", "ErrorIs", "ErrorAs", "ErrorContains", "EqualError", "Is", "As":
	default:
		return false
	}
	return slices.ContainsFunc(call.Args, isErr)
}

// isCallTo reports whether e calls fn.
func isCallTo(pass *analysis.Pass, e ast.Expr, fn *types.Func) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	got, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	return ok && got.Origin() == fn.Origin()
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

// errorType is the universe's error interface.
var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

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
