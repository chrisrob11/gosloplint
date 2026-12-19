package testsleep

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// handedToCode reports whether the function literal at stack[i] is a hook
// the code under test calls: set on a field or a variable of the code, or of
// a fake (a struct type with methods), or passed to a function outside the
// tests. The functions a test table, a subtest or a test helper runs are the
// test's own body.
func handedToCode(pass *analysis.Pass, stack []ast.Node, i int) bool {
	info := pass.TypesInfo
	lit := stack[i].(*ast.FuncLit)
	if fs, ok := stack[i-1].(*ast.CompositeLit); ok && i >= 2 {
		return listOfHooks(pass, stack[:i], fs)
	}
	switch p := stack[i-1].(type) {
	case *ast.KeyValueExpr:
		id, ok := p.Key.(*ast.Ident)
		if !ok || i < 2 {
			return false
		}
		v, ok := info.Uses[id].(*types.Var)
		return ok && v.IsField() && standsIn(pass, info.TypeOf(stack[i-2].(ast.Expr)))
	case *ast.AssignStmt:
		at := slices.Index(p.Rhs, ast.Expr(lit))
		if p.Tok != token.ASSIGN || at < 0 || at >= len(p.Lhs) {
			return false
		}
		switch l := p.Lhs[at].(type) {
		case *ast.SelectorExpr:
			s := info.Selections[l]
			return s == nil || standsIn(pass, s.Recv()) // no selection: a variable of another package
		case *ast.Ident:
			obj := info.Uses[l]
			return obj != nil && obj.Parent() == pass.Pkg.Scope() && !inTestFile(pass, obj)
		}
	case *ast.CallExpr:
		fn := callee(info, p)
		if !slices.Contains(p.Args, ast.Expr(lit)) || fn == nil || fn.Pkg() == nil || fn.Name() == "Go" {
			return false
		}
		return !inTestFile(pass, fn) && !testLibrary(fn.Pkg().Path()) && !slices.ContainsFunc(p.Args, func(a ast.Expr) bool {
			return isTesting(info.TypeOf(a))
		})
	}
	return false
}

// listOfHooks reports whether list, atop stack, is a list of functions the
// test puts in a variable of the code under test, by itself or through
// append (loops = append([]func(){f}, loops...)).
func listOfHooks(pass *analysis.Pass, stack []ast.Node, list *ast.CompositeLit) bool {
	var value ast.Expr = list
	for i := len(stack) - 2; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.CallExpr:
			id, ok := p.Fun.(*ast.Ident)
			if !ok || id.Name != "append" {
				return false
			}
			value = p
		case *ast.AssignStmt:
			at := slices.Index(p.Rhs, value)
			if p.Tok != token.ASSIGN || at < 0 || at >= len(p.Lhs) {
				return false
			}
			id, ok := p.Lhs[at].(*ast.Ident)
			if !ok {
				return false
			}
			obj := pass.TypesInfo.Uses[id]
			return obj != nil && obj.Parent() == pass.Pkg.Scope() && !inTestFile(pass, obj)
		default:
			return false
		}
	}
	return false
}

// standsIn reports whether t, or what it points to, is a type of the code
// under test, or one of the tests' with methods: a fake, not a test table's
// row.
func standsIn(pass *analysis.Pass, t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	return !inTestFile(pass, n.Obj()) || types.NewMethodSet(types.NewPointer(n)).Len() > 0
}

// inTestFile reports whether obj is declared in a test file of the package.
func inTestFile(pass *analysis.Pass, obj types.Object) bool {
	return obj.Pkg() == pass.Pkg && strings.HasSuffix(pass.Fset.Position(obj.Pos()).Filename, "_test.go")
}

// testLibrary reports whether path is that of a package tests are written
// with, whose functions run the literals they are given as the test.
func testLibrary(path string) bool {
	return path == "testing" || strings.HasPrefix(path, "testing/") || strings.Contains(path, "testify") ||
		strings.Contains(path, "gomega") || strings.Contains(path, "ginkgo") || strings.HasSuffix(path, "quicktest")
}

// isTesting reports whether t is a *testing.T, B or F, or a testing.TB.
func isTesting(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" &&
		slices.Contains([]string{"T", "B", "F", "TB"}, n.Obj().Name())
}

// takesTesting reports whether ft has a testing parameter: a function of
// the test, not a fake of something it depends on.
func takesTesting(info *types.Info, ft *ast.FuncType) bool {
	return slices.ContainsFunc(ft.Params.List, func(f *ast.Field) bool { return isTesting(info.TypeOf(f.Type)) })
}

// ownHandler reports whether the sleep sits in a function literal written in
// a test, so no other test shares its delay.
func ownHandler(stack []ast.Node) bool {
	top := topFunc(stack)
	_, lit := innermostFunc(stack).(*ast.FuncLit)
	return lit && top != nil && top.Recv == nil && isEntry(top.Name.Name)
}

// startedFunc reports whether the function literal at stack[i] runs as a
// goroutine: go func() { ... }(), or g.Go(func() ... ).
func startedFunc(stack []ast.Node, i int) bool {
	if i < 2 {
		return false
	}
	call, ok := stack[i-1].(*ast.CallExpr)
	if !ok {
		return false
	}
	if call.Fun == stack[i] {
		_, isGo := stack[i-2].(*ast.GoStmt)
		return isGo
	}
	return startsGo(call) && slices.Contains(call.Args, stack[i].(ast.Expr))
}

// startsGo reports whether call is x.Go(f), as an errgroup.Group and a
// sync.WaitGroup start a goroutine.
func startsGo(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Go" {
		return false
	}
	return slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
		_, lit := a.(*ast.FuncLit)
		return lit
	})
}

// pacesLoad reports whether the sleep is the pace of a loop that gives the
// code load or reads from it, not a wait for a condition: a loop in a
// goroutine with no condition of its own (for { put(); time.Sleep(d) }),
// which runs until what it calls ends it, or one that reads its input (for
// sc.Scan()) as a slow reader does.
func pacesLoad(info *types.Info, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.ForStmt:
			if readsInput(info, n.Cond) {
				return true
			}
			return n.Init == nil && n.Cond == nil && n.Post == nil && inGoroutine(stack) && !waitsOn(info, n)
		case *ast.RangeStmt:
			return false
		}
	}
	return false
}

// readsInput reports whether cond is the next step of a reader: a
// bufio.Scanner's Scan, or the Next of rows.
func readsInput(info *types.Info, cond ast.Expr) bool {
	call, ok := ast.Unparen(cond).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := callee(info, call)
	return fn != nil && fn.Signature().Recv() != nil && len(call.Args) == 0 && (fn.Name() == "Scan" || fn.Name() == "Next")
}

// delayedCall returns the call the sleep puts off, as written, when the
// sleep is the first statement of a goroutine and a call follows it (go
// func() { time.Sleep(d); cancel() }()), or "".
func delayedCall(stack []ast.Node) string {
	list, i := neighbours(stack)
	if i != 0 || len(list) < 2 || !inGoroutine(stack) || stack[len(stack)-3] != ast.Node(innermostFunc(stack).(*ast.FuncLit).Body) {
		return ""
	}
	es, ok := list[1].(*ast.ExprStmt)
	if !ok {
		return ""
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return ""
	}
	if _, lit := call.Fun.(*ast.FuncLit); lit {
		return ""
	}
	if len(call.Args) > 0 {
		return types.ExprString(call.Fun) + "(...)"
	}
	return types.ExprString(call.Fun) + "()"
}

// endToEnd reports whether the file is an integration or end-to-end test, by
// its directory or its name: what it talks to is real, and no fake clock
// reaches it.
func endToEnd(pass *analysis.Pass, file *ast.File) bool {
	name := strings.TrimSuffix(filepath.Base(pass.Fset.Position(file.Pos()).Filename), "_test.go")
	return slices.ContainsFunc(strings.Split(pass.Pkg.Path(), "/"), isEndToEnd) ||
		slices.ContainsFunc(strings.Split(name, "_"), isEndToEnd)
}

func isEndToEnd(word string) bool { return word == "integration" || word == "e2e" }

// servedDelay reports whether the sleep's duration reads a field of what a
// call in the test returned (time.Duration(lease.TTL) * time.Second): the
// server gave the delay, and the test follows it.
func servedDelay(info *types.Info, stack []ast.Node, call *ast.CallExpr) bool {
	top := topFunc(stack)
	if top == nil {
		return false
	}
	found := false
	ast.Inspect(call.Args[0], func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || found {
			return !found
		}
		id, ok := sel.X.(*ast.Ident)
		s := info.Selections[sel]
		if !ok || s == nil || s.Kind() != types.FieldVal {
			return true
		}
		for _, v := range assigned(info, top.Body, info.Uses[id]) {
			_, isCall := ast.Unparen(v).(*ast.CallExpr)
			found = found || isCall
		}
		return !found
	})
	return found
}
