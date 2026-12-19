// Package emptyskip defines an Analyzer that reports tests whose whole body
// is a skip, and so pass while running nothing.
//
// A test named for a behaviour but holding only t.Skip("...") is worse than
// an absent test: an absent test is a visible gap, while a skipped one
// occupies the name, appears in the count, and reads as coverage.
//
// Not reported:
//   - a skip guarded by a condition, the standard environment gate;
//   - a skip with statements behind it, which is pending work: a written test
//     that passes the day the bug is fixed;
//   - a subtest created inside a conditional, which documents a per-case N/A.
//
// A `//emptyskip:ok <reason>` comment on the line above the skip records a
// stub that is empty on purpose. The reason is required: a bare marker is
// itself reported. So does a skip message that says the test is pending
// and why ("pending: finalization lives in the JS action; assert here once
// it lands"): the skip itself is the record, and a marker would repeat it.
package emptyskip

import (
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/chrisrob11/gosloplint/internal/reason"
	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Analyzer reports tests and subtests whose body is only a skip.
var Analyzer = &analysis.Analyzer{
	Name:     "emptyskip",
	Doc:      "emptyskip: report tests whose whole body is t.Skip\n\nA test or unconditional subtest whose only statement is t.Skip, t.Skipf or t.SkipNow reports green and runs nothing. A `//emptyskip:ok <reason>` comment on the line above the skip exempts it.",
	URL:      "https://github.com/chrisrob11/gosloplint#emptyskip",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

// Marker is the comment that, with a reason after it, on the line above a
// skip exempts the test. A reason that would fit any test is none.
const Marker = "//emptyskip:ok"

func run(pass *analysis.Pass) (any, error) {
	ins := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	filter := []ast.Node{(*ast.FuncDecl)(nil), (*ast.CallExpr)(nil)}
	ins.WithStack(filter, func(n ast.Node, push bool, stack []ast.Node) bool {
		if !push || !testapi.IsTestFile(pass.Fset, n) {
			return true
		}
		switch node := n.(type) {
		case *ast.FuncDecl:
			if isTestFunc(pass, node) {
				check(pass, stack[0].(*ast.File), node.Body, node.Name.Name)
			}
		case *ast.CallExpr:
			if name, body, ok := subtest(pass, node); ok && !conditionallyCreated(stack) {
				check(pass, stack[0].(*ast.File), body, name)
			}
		}
		return true
	})
	return nil, nil
}

// isTestFunc reports whether decl is `func TestXxx(t *testing.T)`.
func isTestFunc(pass *analysis.Pass, decl *ast.FuncDecl) bool {
	if decl.Body == nil || decl.Recv != nil || !strings.HasPrefix(decl.Name.Name, "Test") {
		return false
	}
	fn, ok := pass.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return false
	}
	params := fn.Signature().Params()
	if params.Len() != 1 {
		return false
	}
	name, ptr := testapi.TestingName(params.At(0).Type())
	return ptr && name == "T"
}

// subtest returns the name and body of a t.Run("name", func(t *testing.T){...})
// call. A computed name is reported as "subtest".
func subtest(pass *analysis.Pass, call *ast.CallExpr) (name string, body *ast.BlockStmt, ok bool) {
	if !testapi.IsTestingMethod(pass.TypesInfo, call, "Run") || len(call.Args) != 2 {
		return "", nil, false
	}
	fn, isFn := call.Args[1].(*ast.FuncLit)
	if !isFn {
		return "", nil, false
	}
	name = "subtest"
	if lit, isLit := call.Args[0].(*ast.BasicLit); isLit {
		name = strings.Trim(lit.Value, "\"`")
	}
	return name, fn.Body, true
}

// check reports body when it holds nothing but a skip. A body of more than
// one statement is pending work, not a stub, and is left alone.
func check(pass *analysis.Pass, file *ast.File, body *ast.BlockStmt, name string) {
	if body == nil || len(body.List) != 1 {
		return
	}
	expr, ok := body.List[0].(*ast.ExprStmt)
	if !ok {
		return
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok || !testapi.IsTestingMethod(pass.TypesInfo, call, "Skip", "Skipf", "SkipNow") {
		return
	}
	why, marked := exemption(pass, file, expr)
	switch {
	case !marked && pending(pass, call):
	case !marked:
		pass.Reportf(expr.Pos(), "%s: test body is only a skip: it reports green and runs nothing. Write the test, or delete it; if the behaviour cannot be tested, say why with %s <reason> above the skip", name, Marker)
	case why == "":
		pass.Reportf(expr.Pos(), "%s: %s needs a reason after it: why can this behaviour not be tested?", name, Marker)
	case reason.Vacuous(why):
		pass.Reportf(expr.Pos(), "%s: %s %q is no reason, it would fit any test: say why this behaviour cannot be tested, or write the test; until then it exempts nothing",
			name, Marker, why)
	}
}

// pendingWord is the word a skip message uses for work tracked to land.
var pendingWord = regexp.MustCompile(`(?i)\bpending\b`)

// pending reports whether call's message, a string constant, says the test
// is pending and gives a reason beyond the word: what it waits for, which
// a reader can check. "pending" alone, or with a reason that would fit any
// test ("pending: todo"), is none.
func pending(pass *analysis.Pass, call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	tv := pass.TypesInfo.Types[call.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return false
	}
	msg := constant.StringVal(tv.Value)
	if !pendingWord.MatchString(msg) {
		return false
	}
	why := strings.Trim(pendingWord.ReplaceAllString(msg, ""), " \t\n-—:;,.()")
	return why != "" && !reason.Vacuous(why)
}

// conditionallyCreated reports whether the nearest enclosing statement that
// is not a block is a conditional. A subtest created inside one exists only
// for some cases, so an empty body there is a documented N/A.
func conditionallyCreated(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.CaseClause, *ast.CommClause:
			return true
		case *ast.FuncDecl, *ast.FuncLit:
			return false
		}
	}
	return false
}

// exemption looks for the marker in a comment ending on the line above stmt,
// returning the reason written after it. marked is true whenever the marker
// is present, so a bare marker can be reported rather than honoured.
func exemption(pass *analysis.Pass, file *ast.File, stmt ast.Stmt) (reason string, marked bool) {
	line := pass.Fset.Position(stmt.Pos()).Line
	for _, group := range file.Comments {
		if pass.Fset.Position(group.End()).Line != line-1 {
			continue
		}
		for _, c := range group.List {
			text := strings.TrimSpace(c.Text)
			if !strings.HasPrefix(text, Marker) {
				continue
			}
			rest := strings.TrimSpace(strings.TrimPrefix(text, Marker))
			return strings.TrimSpace(strings.TrimLeft(rest, "-—:")), true
		}
	}
	return "", false
}
