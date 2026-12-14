// Package loopwait defines an Analyzer that reports a future created and
// waited on in the same loop iteration: the N+1 shape that turns a batch of
// reads that could run concurrently into one round trip per item.
//
// A client whose reads return futures (tr.Get(k) starts the read, .Get()
// waits for it) can issue every read of a loop before waiting on any, so
// they share one round trip. Writing tr.Get(k).Get() inside the loop waits
// on each before issuing the next.
//
// Reported, in non-test, non-generated files:
//   - X.C(args).R() inside a for or range body, where C is a method that
//     starts a read (the -create flag, default Get) called with at least one
//     argument, and R a method that waits on it (the -resolve flag, default
//     Get,MustGet) called with none;
//   - inside a for or range body, a call to a function or method of the same
//     package whose body does that outside any loop of its own: the N+1
//     hidden one call away. Only one level is followed, and the callee is
//     resolved by object, never by name.
//
// A flag entry is a method name, or pkg/path.Type.Method to match only that
// one.
//
// Not reported:
//   - a future created in the loop and waited on after it, the fix;
//   - a read and wait outside any loop;
//   - anything inside a function literal in the loop body, which may run
//     later or concurrently (a goroutine, a callback), and a loop's own
//     header;
//   - a hit in a nested loop more than once: each loop body is read without
//     its nested loops, which are read on their own.
package loopwait

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// Default values of the -create and -resolve flags.
const (
	DefaultCreate  = "Get"
	DefaultResolve = "Get,MustGet"
)

// Analyzer reports a future created and waited on in one loop iteration.
// Its methods come from the -create and -resolve flags; New builds one with
// explicit settings instead.
var Analyzer = newAnalyzer(split(DefaultCreate), split(DefaultResolve), true)

// Settings configures an Analyzer built by New. An empty list means its
// default.
type Settings struct {
	// Create are the methods that start a read and return its future.
	Create []string
	// Resolve are the methods that wait on a future.
	Resolve []string
}

// New returns a loopwait Analyzer configured by s rather than by flags.
func New(s Settings) *analysis.Analyzer {
	c, r := split(DefaultCreate), split(DefaultResolve)
	if len(s.Create) > 0 {
		c = s.Create
	}
	if len(s.Resolve) > 0 {
		r = s.Resolve
	}
	return newAnalyzer(c, r, false)
}

func split(s string) []string { return strings.Split(s, ",") }

func newAnalyzer(create, resolve []string, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "loopwait",
		Doc:  "loopwait: report a future created and waited on in the same loop iteration\n\nReports X.Get(k).Get() (the methods are set by -create and -resolve) inside a for or range body, and a loop calling a same-package helper that does one: one round trip per item, where issuing every read before the loop and waiting after it shares one.",
		URL:  "https://github.com/chrisrob11/gosloplint#loopwait",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		(&checker{pass: pass, create: create, resolve: resolve}).run()
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(listflag.List{Items: &create}, "create",
			"comma-separated methods that start a read and return its future: a name, or pkg/path.Type.Method")
		a.Flags.Var(listflag.List{Items: &resolve}, "resolve",
			"comma-separated methods that wait on a future: a name, or pkg/path.Type.Method")
	}
	return a
}

type checker struct {
	pass            *analysis.Pass
	create, resolve []string
}

func (c *checker) run() {
	var files []*ast.File
	for _, f := range c.pass.Files {
		if !strings.HasSuffix(c.pass.Fset.File(f.Pos()).Name(), "_test.go") && !ast.IsGenerated(f) {
			files = append(files, f)
		}
	}
	helpers := c.helpers(files)
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch loop := n.(type) {
			case *ast.ForStmt:
				c.loopBody(loop.Body, helpers)
			case *ast.RangeStmt:
				c.loopBody(loop.Body, helpers)
			}
			return true
		})
	}
}

// helpers returns the package's functions and methods whose body waits on a
// future outside any loop or function literal of its own.
func (c *checker) helpers(files []*ast.File) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fn, ok := c.pass.TypesInfo.Defs[fd.Name].(*types.Func); ok && c.waitsOutsideLoops(fd.Body) {
				out[fn] = true
			}
		}
	}
	return out
}

func (c *checker) waitsOutsideLoops(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			return false
		case *ast.CallExpr:
			found = found || c.isWait(v)
		}
		return !found
	})
	return found
}

// loopBody reports the waits and helper calls in body, skipping nested
// loops and function literals.
func (c *checker) loopBody(body *ast.BlockStmt, helpers map[*types.Func]bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if c.isWait(v) {
				c.pass.Reportf(v.Pos(), "%s creates a future and waits on it in the same loop iteration: one round trip per item. Issue every read before the loop and wait on them after it",
					types.ExprString(v))
				return true
			}
			if fn := typeutil.StaticCallee(c.pass.TypesInfo, v); fn != nil && helpers[fn] {
				c.pass.Reportf(v.Pos(), "%s waits on a future it creates, and is called here once per loop iteration: one round trip per item. Issue the reads before the loop, or pass %s what it reads",
					fn.Name(), fn.Name())
			}
		}
		return true
	})
}

// isWait reports whether call is X.C(args).R() with C a create method
// taking at least one argument and R a resolve method taking none.
func (c *checker) isWait(call *ast.CallExpr) bool {
	if len(call.Args) != 0 || !c.method(call, c.resolve) {
		return false
	}
	sel := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	inner, ok := ast.Unparen(sel.X).(*ast.CallExpr)
	return ok && len(inner.Args) > 0 && c.method(inner, c.create)
}

// method reports whether call calls a method named in names.
func (c *checker) method(call *ast.CallExpr, names []string) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := c.pass.TypesInfo.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	fn := s.Obj().(*types.Func)
	key := funcname.Key(fn)
	for _, n := range names {
		if n == fn.Name() || key != "" && n == key {
			return true
		}
	}
	return false
}
