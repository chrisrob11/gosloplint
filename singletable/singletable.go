// Package singletable defines an Analyzer that reports a test ranging over a
// table of one case.
//
// A table earns its loop from a second row. With one, the struct type, the
// literal and the loop are scaffolding around a single call: write the case
// directly. Reported, in a Test function of a _test.go file, is a for ... range
// over a slice composite literal with exactly one element, written in the
// range clause or held in a local that is used only by that loop.
package singletable

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Analyzer reports a table-driven loop over one case.
var Analyzer = &analysis.Analyzer{
	Name: "singletable",
	Doc:  "singletable: report a test that ranges over a table of one case\n\nA for-range over a slice literal with one element, inline or in a local used only by the loop, is scaffolding around one case; write the case directly.",
	URL:  "https://github.com/chrisrob11/gosloplint#singletable",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, file) {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Body != nil && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				check(pass, fn)
			}
		}
	}
	return nil, nil
}

func check(pass *analysis.Pass, fn *ast.FuncDecl) {
	locals := map[types.Object]*ast.CompositeLit{}
	uses := map[types.Object]int{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				bind(pass, locals, n.Lhs[0], n.Rhs[0])
			}
		case *ast.ValueSpec:
			if len(n.Names) == 1 && len(n.Values) == 1 {
				bind(pass, locals, n.Names[0], n.Values[0])
			}
		case *ast.Ident:
			if obj := pass.TypesInfo.Uses[n]; obj != nil {
				uses[obj]++
			}
		}
		return true
	})
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		rs, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		lit, _ := ast.Unparen(rs.X).(*ast.CompositeLit)
		if id, ok := ast.Unparen(rs.X).(*ast.Ident); ok {
			if obj := pass.TypesInfo.Uses[id]; obj != nil && uses[obj] == 1 {
				lit = locals[obj]
			}
		}
		if lit != nil && len(lit.Elts) == 1 && isSlice(pass.TypesInfo, lit) {
			pass.Reportf(rs.Pos(), "this loop ranges over a table of one case: write the case directly")
		}
		return true
	})
}

func bind(pass *analysis.Pass, locals map[types.Object]*ast.CompositeLit, lhs, rhs ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	lit, isLit := ast.Unparen(rhs).(*ast.CompositeLit)
	if !ok || !isLit {
		return
	}
	if obj := pass.TypesInfo.Defs[id]; obj != nil {
		locals[obj] = lit
	}
}

func isSlice(info *types.Info, lit *ast.CompositeLit) bool {
	t := info.TypeOf(lit)
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Slice)
	return ok
}
