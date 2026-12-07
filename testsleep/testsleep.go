// Package testsleep defines an Analyzer that reports time.Sleep in a test
// file.
//
// A test that sleeps to wait for something is a flaky test: the sleep is too
// short on a loaded machine and too long everywhere else. Poll the condition
// with a deadline instead, or inject a clock. A sleep that is itself the thing
// under test is suppressed with //gosloplint:ignore testsleep <why>.
package testsleep

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Analyzer reports a call to time.Sleep in a _test.go file.
var Analyzer = &analysis.Analyzer{
	Name: "testsleep",
	Doc:  "testsleep: report time.Sleep in a test file\n\nSleeping to wait for something makes a test flaky. Poll the condition with a deadline instead; a sleep that is the thing under test is suppressed with //gosloplint:ignore testsleep <why>.",
	URL:  "https://github.com/chrisrob11/gosloplint#testsleep",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, file) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if ok && isSleep(pass.TypesInfo, call) {
				pass.Reportf(call.Pos(), "time.Sleep in a test waits a fixed time and not for the condition: poll the condition with a deadline instead")
			}
			return true
		})
	}
	return nil, nil
}

func isSleep(info *types.Info, call *ast.CallExpr) bool {
	var id *ast.Ident
	switch f := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = f.Sel
	case *ast.Ident:
		id = f
	default:
		return false
	}
	fn, ok := info.Uses[id].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "Sleep"
}
