package testsleep

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// maxWrite is the longest constant sleep before a file is written that is
// judged to wait for the file's clock and not for something to start.
const maxWrite = 100 * time.Millisecond

// pacesLoop reports whether the sleep is a statement of a loop's body that
// no check of the pass follows: it spaces the passes, and waits for nothing
// one of them tests.
func pacesLoop(stack []ast.Node) bool {
	list, i := neighbours(stack)
	if i < 0 || len(stack) < 4 || callsFail(list[i+1:]) || asserts(list[i+1:]) {
		return false
	}
	switch stack[len(stack)-4].(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		return true
	}
	return false
}

// asserts reports whether one of list calls an assertion package (assert.Equal,
// require.NoError) as a statement of its own.
func asserts(list []ast.Stmt) bool {
	return slices.ContainsFunc(list, func(s ast.Stmt) bool {
		es, ok := s.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && (id.Name == "assert" || id.Name == "require")
	})
}

// measuredAgainst reports whether the test fails when what it measured is
// less than the sleep's duration, which it names (masking < hold): the delay
// is what the test measures, and a longer one on a loaded machine passes too.
func measuredAgainst(info *types.Info, stack []ast.Node, sleep *ast.CallExpr) bool {
	top := topFunc(stack)
	id, ok := ast.Unparen(sleep.Args[0]).(*ast.Ident)
	if !ok || top == nil {
		return false
	}
	d := info.Uses[id]
	found := false
	ast.Inspect(top.Body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || !fails(ifs.Body) {
			return !found
		}
		ast.Inspect(ifs.Cond, func(n ast.Node) bool {
			if bin, ok := n.(*ast.BinaryExpr); ok {
				found = found || bin.Op == token.LSS && uses(info, bin.Y, d) || bin.Op == token.GTR && uses(info, bin.X, d)
			}
			return !found
		})
		return !found
	})
	return found
}

// randomDelay reports whether the sleep's duration is drawn at random: it
// varies how the test's parts interleave, on purpose.
func randomDelay(sleep *ast.CallExpr) bool {
	found := false
	ast.Inspect(sleep.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			for _, w := range camel.Words(id.Name) {
				w = strings.ToLower(w)
				found = found || strings.HasPrefix(w, "rand") || w == "jitter"
			}
		}
		return !found
	})
	return found
}

// setsTimeout reports whether the sleep's duration reads a timeout the test
// sets (clientTimeout = 25*time.Millisecond): the delay is already set from
// the timeout it is measured against, as short as the test chose.
func setsTimeout(info *types.Info, stack []ast.Node, sleep *ast.CallExpr) bool {
	top := topFunc(stack)
	if top == nil {
		return false
	}
	found := false
	ast.Inspect(sleep.Args[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			v, isVar := info.Uses[id].(*types.Var)
			found = found || isVar && slices.ContainsFunc(assigned(info, top.Body, v), func(e ast.Expr) bool { return info.Types[e].Value != nil })
		}
		return !found
	})
	return found
}

// beforeWrite reports whether the sleep, a constant of at most maxWrite, is
// followed by a write of a file: os.WriteFile, or a helper of the tests
// that calls it.
func beforeWrite(pass *analysis.Pass, stack []ast.Node, sleep *ast.CallExpr) bool {
	d, ok := constantDuration(pass.TypesInfo, sleep.Args[0])
	list, i := neighbours(stack)
	if !ok || d > maxWrite || i < 1 || i+1 >= len(list) {
		return false
	}
	found := false
	ast.Inspect(list[i+1], func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			fn := callee(pass.TypesInfo, call)
			found = found || fn != nil && writesFile(pass, fn)
		}
		_, lit := n.(*ast.FuncLit)
		return !found && !lit
	})
	return found
}

// writesFile reports whether fn is os.WriteFile, or a function of the test
// files that calls it.
func writesFile(pass *analysis.Pass, fn *types.Func) bool {
	if fn.Pkg() != nil && fn.Pkg().Path() == "os" && fn.Name() == "WriteFile" {
		return true
	}
	for _, f := range pass.Files {
		for _, d := range f.Decls {
			if decl, ok := d.(*ast.FuncDecl); ok && decl.Body != nil && pass.TypesInfo.Defs[decl.Name] == fn {
				return inTestFile(pass, fn) && calls(pass.TypesInfo, decl.Body, "os", "WriteFile")
			}
		}
	}
	return false
}
