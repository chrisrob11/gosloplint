package cannotfail

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/camel"
	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// smokeWords in a comment on or in a test say it checks only that the code
// survives: a test for a panic, a race, a hang, a stress or soak run.
var smokeWords = regexp.MustCompile(`(?i)\b(panic|panics|panicked|panicking|crash|crashes|crashed|race|races|racy|` +
	`concurrent|concurrently|concurrency|hang|hangs|deadlock|deadlocks|infinite loop|loop forever|` +
	`stress|stresses|soak|smoke)\b`)

// nilName in a test's name says it checks that a nil receiver or argument is
// survived: TestNilTrimmerMark, TestSetAttr_NilSpan, "nil receiver".
var nilName = regexp.MustCompile(`(?i)\bnil\b`)

// noAsserts reports the Test functions and t.Run literals of f that can
// neither fail nor skip; a body holding a subtest is judged by its
// subtests. Left alone, as the docs list: a test that says it only checks
// the code survives (a parameter _, a smoke word, a panic-guard parent), an
// os/exec helper process, goroutines waited for (-race asserts), and a
// compile-time check of a closed set.
func noAsserts(c *checker, f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil || !c.isTest(fd) || !named(fd.Type) || judged(c, fd.Body) || smoke(c, f, fd, fd.Body) ||
			smokeName(fd.Name.Name) || helperProcess(c, fd.Body) || nilReceiver(c, fd.Body) || raced(fd.Body) || closedSet(c, fd.Body) {
			continue
		}
		switch compileTimeOnly(c, fd.Body) {
		case interfaceAssertions:
			c.report(fd.Name, NoAssert, fd.Name.Name+" only holds a compile-time interface check, which the build does "+
				"whether the test runs or not: move the var _ line to package level beside the type, where it documents "+
				"the contract, and delete the test")
			continue
		case signatureAssertions:
			// var _ func(string) (T, error) = F: a named record that an API
			// keeps its shape, which fails the build when it changes.
			continue
		}
		if !runsCode(c, fd.Body) {
			c.report(fd.Name, NoAssert, fd.Name.Name+" runs no code under test, so it passes whatever the code does: call the code its name "+
				"promises to check and assert on the result, or delete the test")
			continue
		}
		c.report(fd.Name, NoAssert, fd.Name.Name+" calls no t.Error, t.Fatal or assertion, directly or through a helper, so it passes "+
			"whatever the code does: assert on a result"+panicEscape(c, fd.Type, fd.Body))
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil || c.isTest(fd) && panicGuard(fd) {
			continue
		}
		emptySubtests(c, f, fd.Body)
	}
}

// emptySubtests reports the t.Run literals in body that can neither fail
// nor skip.
func emptySubtests(c *checker, f *ast.File, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		lit, ok := c.subtest(call)
		if !ok || !named(lit.Type) || judged(c, lit.Body) || feedsParent(c, lit) || smoke(c, f, call, lit.Body) ||
			nilReceiver(c, lit.Body) || raced(lit.Body) || closedSet(c, lit.Body) || compileTimeOnly(c, lit.Body) != notCompileTime {
			return true
		}
		name := "subtest"
		if b, ok := call.Args[0].(*ast.BasicLit); ok {
			if smokeName(b.Value) {
				return true
			}
			name += " " + b.Value
		}
		if !runsCode(c, lit.Body) {
			c.report(call, EmptySubtest, name+" runs no code under test, so it passes whatever the code does: call the code its name "+
				"promises to check and assert on the result, or delete it")
			return true
		}
		c.report(call, EmptySubtest, name+" calls no t.Error, t.Fatal or assertion, directly or through a helper, so it passes "+
			"whatever the code does: assert on a result, or drop it"+panicEscape(c, lit.Type, lit.Body))
		return true
	})
}

// runsCode reports whether body calls anything but the testing package,
// fmt and log: a body that is empty, or only logs, has no result to assert
// on.
func runsCode(c *checker, body *ast.BlockStmt) bool {
	info := c.pass.TypesInfo
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		if tv := info.Types[call.Fun]; tv.IsType() || tv.IsBuiltin() {
			return true
		}
		fn, ok := typeutil.Callee(info, call).(*types.Func)
		found = !ok || fn.Pkg() == nil || !slices.Contains([]string{"testing", "fmt", "log"}, fn.Pkg().Path())
		return !found
	})
	return found
}

// panicEscape is how a test with its one parameter ft says it only checks
// for a panic: by naming the parameter _ when body does not use it, else
// (t.Parallel, t.TempDir) by saying so in a comment, or by asserting the
// side effect the code must not have.
func panicEscape(c *checker, ft *ast.FuncType, body *ast.BlockStmt) string {
	param := c.pass.TypesInfo.Defs[ft.Params.List[0].Names[0]]
	used := false
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !used {
			used = c.pass.TypesInfo.Uses[id] == param
		}
		return !used
	})
	if !used {
		return "; if it only checks for a panic, name the parameter _ to say so"
	}
	return "; if it only checks for a panic, say so in a comment on it (\"must not panic\"), or assert the side effect the code must not have"
}

// raced reports whether body starts goroutines (a go statement, or a Go
// method of a sync.WaitGroup or errgroup) and waits for them: such a test
// asserts under -race that the code shares nothing unguarded.
func raced(body *ast.BlockStmt) bool {
	spawns, waits := false, false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			spawns = true
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok {
				spawns = spawns || sel.Sel.Name == "Go"
				waits = waits || sel.Sel.Name == "Wait"
			}
		}
		return true
	})
	return spawns && waits
}

// closedSet reports whether body only builds a composite literal of an
// interface's values ([]typedValueShape{typedStringShape{}, ...}) and calls
// methods with no results on them: each element compiles only if its type
// implements the interface, so the build is the check of the closed set.
func closedSet(c *checker, body *ast.BlockStmt) bool {
	info := c.pass.TypesInfo
	lit, calls := false, true
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			var elem types.Type
			switch u := info.TypeOf(n).Underlying().(type) {
			case *types.Slice:
				elem = u.Elem()
			case *types.Array:
				elem = u.Elem()
			}
			if elem != nil && types.IsInterface(elem) && elem.Underlying().(*types.Interface).NumMethods() > 0 && len(n.Elts) > 0 {
				lit = true
				return false
			}
		case *ast.CallExpr:
			if tv := info.Types[n.Fun]; tv.IsType() || tv.IsBuiltin() {
				return true
			}
			sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr)
			s := info.Selections[sel]
			calls = calls && ok && s != nil && types.IsInterface(s.Recv()) && s.Obj().(*types.Func).Signature().Results().Len() == 0
		}
		return true
	})
	return lit && calls
}

// judged reports whether body can fail or skip, or holds a subtest that is
// judged on its own.
func judged(c *checker, body *ast.BlockStmt) bool {
	if c.fails(body, false) {
		return true
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !found {
			_, found = c.subtest(call)
		}
		return !found
	})
	return found
}

// feedsParent reports whether lit assigns a variable declared outside it or
// sends on a channel: the test around it then checks what the subtest did.
func feedsParent(c *checker, lit *ast.FuncLit) bool {
	found := false
	outer := func(e ast.Expr) {
		if v := rootVar(c.pass.TypesInfo, e); v != nil && (v.Pos() < lit.Pos() || v.Pos() >= lit.End()) {
			found = true
		}
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				outer(l)
			}
		case *ast.IncDecStmt:
			outer(n.X)
		case *ast.SendStmt:
			found = true
		}
		return !found
	})
	return found
}

// panicWords in a test's name or doc say it guards against a panic or a
// crash: each of its subtests is a case of that guard.
var panicWords = regexp.MustCompile(`(?i)\b(panic|panics|panicked|panicking|crash|crashes|crashed)\b`)

// panicGuard reports whether the test fd's name or doc says it guards
// against a panic (TestWrappedNilColourDoesNotPanic), so a subtest of it
// that asserts nothing checks only that its case does not panic.
func panicGuard(fd *ast.FuncDecl) bool {
	return panicWords.MatchString(strings.Join(camel.Words(fd.Name.Name), " ")) || fd.Doc != nil && panicWords.MatchString(fd.Doc.Text())
}

// smoke reports whether a comment in body, or ending on the line above at,
// holds a smoke word.
func smoke(c *checker, f *ast.File, at ast.Node, body *ast.BlockStmt) bool {
	above := c.pass.Fset.Position(at.Pos()).Line - 1
	for _, g := range f.Comments {
		in := body.Pos() <= g.Pos() && g.End() <= body.End()
		if (in || c.pass.Fset.Position(g.End()).Line == above) && smokeWords.MatchString(g.Text()) {
			return true
		}
	}
	return false
}

// smokeName reports whether a test's name, read as words, holds a smoke
// word or nil: TestConcurrentWrites, TestStressCreate, TestNilSpan,
// t.Run("no panic", ...).
func smokeName(name string) bool {
	words := strings.Join(camel.Words(name), " ")
	return smokeWords.MatchString(words) || nilName.MatchString(words)
}

// nilReceiver reports whether body calls a method on a nil pointer: a
// variable declared without a value (var tr *Trimmer) or set to nil, or a
// conversion of nil. Asserting nothing, such a test says the method is safe
// on nil, and the only way it can fail is the panic it guards against.
func nilReceiver(c *checker, body *ast.BlockStmt) bool {
	info := c.pass.TypesInfo
	nils := map[types.Object]bool{}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i, id := range n.Names {
				_, ptr := info.TypeOf(id).(*types.Pointer)
				if ptr && (len(n.Values) == 0 || i < len(n.Values) && isNil(c, n.Values[i])) {
					nils[info.Defs[id]] = true
				}
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok && isNil(c, n.Rhs[i]) {
						nils[info.Defs[id]] = true
					}
				}
			}
		case *ast.CallExpr:
			sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if s := info.Selections[sel]; s == nil || s.Kind() != types.MethodVal {
				return true
			}
			if id, ok := ast.Unparen(sel.X).(*ast.Ident); ok && nils[info.Uses[id]] {
				found = true
			}
			found = found || isNil(c, sel.X)
		}
		return !found
	})
	return found
}

// isNil reports whether e is nil or a conversion of nil, (*T)(nil).
func isNil(c *checker, e ast.Expr) bool {
	e = ast.Unparen(e)
	if c.pass.TypesInfo.Types[e].IsNil() {
		return true
	}
	call, ok := e.(*ast.CallExpr)
	return ok && len(call.Args) == 1 && c.pass.TypesInfo.Types[call.Fun].IsType() && c.pass.TypesInfo.Types[call.Args[0]].IsNil()
}

// assertionKind sorts a body of compile-time assertions.
type assertionKind int

const (
	notCompileTime assertionKind = iota
	// interfaceAssertions: only var _ I = T{}, which belongs at package
	// level beside the type.
	interfaceAssertions
	// signatureAssertions: var _ T = v with some T not an interface (a
	// func signature, a struct an alias must stay), a compatibility
	// record whose test name says what it keeps.
	signatureAssertions
)

// bookkeeping reports whether st is t.Parallel() or t.Helper(), which say
// how a test runs and check nothing.
func (c *checker) bookkeeping(st ast.Stmt) bool {
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := testapi.TestingMethod(c.pass.TypesInfo, call)
	return ok && (fn.Name() == "Parallel" || fn.Name() == "Helper")
}

// compileTimeOnly sorts body by whether it holds nothing but compile-time
// assertions, var _ T = v.
func compileTimeOnly(c *checker, body *ast.BlockStmt) assertionKind {
	if len(body.List) == 0 {
		return notCompileTime
	}
	kind, decls := interfaceAssertions, 0
	for _, st := range body.List {
		if c.bookkeeping(st) {
			continue
		}
		decls++
		decl, ok := st.(*ast.DeclStmt)
		if !ok {
			return notCompileTime
		}
		gen, ok := decl.Decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			return notCompileTime
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || vs.Type == nil || len(vs.Values) == 0 {
				return notCompileTime
			}
			for _, id := range vs.Names {
				if id.Name != "_" {
					return notCompileTime
				}
			}
			if !types.IsInterface(c.pass.TypesInfo.TypeOf(vs.Type)) {
				kind = signatureAssertions
			}
		}
	}
	if decls == 0 {
		return notCompileTime
	}
	return kind
}

// helperProcess reports whether body opens with if os.Getenv(...) == or !=
// something { return }, the entry of a helper process.
func helperProcess(c *checker, body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return false
	}
	ifs, ok := body.List[0].(*ast.IfStmt)
	if !ok || ifs.Init != nil || ifs.Else != nil || len(ifs.Body.List) != 1 {
		return false
	}
	ret, isRet := ifs.Body.List[0].(*ast.ReturnStmt)
	bin, isBin := ifs.Cond.(*ast.BinaryExpr)
	if !isRet || len(ret.Results) != 0 || !isBin || bin.Op != token.EQL && bin.Op != token.NEQ {
		return false
	}
	return slices.ContainsFunc([]ast.Expr{bin.X, bin.Y}, func(e ast.Expr) bool {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok {
			return false
		}
		fn, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
		return ok && fn.Pkg() != nil && fn.Pkg().Path() == "os" && fn.Name() == "Getenv"
	})
}

// named reports whether the function's one parameter has a name other than _.
func named(ft *ast.FuncType) bool {
	ps := ft.Params.List
	return len(ps) == 1 && len(ps[0].Names) == 1 && ps[0].Names[0].Name != "_"
}
