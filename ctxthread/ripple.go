package ctxthread

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// ripple names what must change with the signature of obj, the function f,
// and that no compile error of this build shows: the files its build
// constraints leave out, and the interfaces a type assertion tests for.
func (m *maker) ripple(f string, obj types.Object) string {
	fn, ok := obj.(*types.Func)
	if !ok {
		return ""
	}
	var out string
	if names := m.st.otherBuilds(m.pass, fn); len(names) > 0 {
		out = ". " + listed(names) + ", which this build leaves out, uses or declares " + f + " too: change it in the same edit, as only that build would fail"
	}
	if names := m.st.assertedWith(m.pass, fn); len(names) > 0 {
		out += ". Change " + f + " in " + listed(names) + " too, or a type assertion to it fails with no compile error"
	}
	return out
}

// listed joins at most three of names.
func listed(names []string) string {
	if n := len(names) - 3; n > 0 {
		names = append(slices.Clone(names[:3]), strconv.Itoa(n)+" more")
	}
	return strings.Join(names, ", ")
}

// otherBuilds names the files of the package that its build constraints
// leave out and that declare or call fn.
func (st *state) otherBuilds(pass *analysis.Pass, fn *types.Func) []string {
	if st.ignored == nil {
		st.ignored = parseIgnored(pass)
	}
	var out []string
	for name, f := range st.ignored {
		if mentionsFunc(f, fn) {
			out = append(out, filepath.Base(name))
		}
	}
	slices.Sort(out)
	return out
}

// parseIgnored parses the files of the package that its build constraints
// leave out. One that does not parse is skipped.
func parseIgnored(pass *analysis.Pass) map[string]*ast.File {
	out := map[string]*ast.File{}
	fset := token.NewFileSet()
	for _, name := range pass.IgnoredFiles {
		if filepath.Ext(name) != ".go" {
			continue
		}
		src, err := pass.ReadFile(name)
		if err != nil {
			src, err = os.ReadFile(name)
		}
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err == nil && f.Name.Name == pass.Pkg.Name() {
			out[name] = f
		}
	}
	return out
}

// mentionsFunc reports whether f, a file with no type information,
// declares fn, or calls something of its name with as many arguments.
func mentionsFunc(f *ast.File, fn *types.Func) bool {
	recv := fn.Signature().Recv()
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			same := x.Recv == nil && recv == nil || x.Recv != nil && recv != nil && receiverName(x) == typeName(recv.Type())
			found = found || x.Name.Name == fn.Name() && same
		case *ast.CallExpr:
			_, isMethod := ast.Unparen(x.Fun).(*ast.SelectorExpr)
			found = found || calleeName(x) == fn.Name() && isMethod == (recv != nil) && len(x.Args) == fn.Signature().Params().Len()
		}
		return !found
	})
	return found
}

// receiverName is the name of the type decl is a method of, or "".
func receiverName(decl *ast.FuncDecl) string {
	t := decl.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// typeName is the name of t, or of what t points to, or "".
func typeName(t types.Type) string {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj().Name()
	}
	return ""
}

// assertion is an interface some code of the package tests a value for
// with a type assertion or a type switch.
type assertion struct {
	name  string
	iface *types.Interface
}

// assertions collects the interfaces of this module that files assert to,
// and those the package exports, which other packages may. One with no name
// is named by where it is written.
func assertions(pass *analysis.Pass, files []*ast.File) []assertion {
	out := []assertion{}
	add := func(e ast.Expr) {
		t := pass.TypesInfo.TypeOf(e)
		if t == nil || !types.IsInterface(t) {
			return
		}
		name := "the interface at " + place(pass, e)
		if n, ok := types.Unalias(t).(*types.Named); ok {
			if n.Obj().Pkg() == nil || !modrel.Owns(pass, n.Obj().Pkg()) {
				return
			}
			name = types.ExprString(e)
		}
		if !slices.ContainsFunc(out, func(a assertion) bool { return a.name == name }) {
			out = append(out, assertion{name, t.Underlying().(*types.Interface)})
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				if _, ok := x.Type.(*ast.InterfaceType); ok && x.Name.IsExported() && x.TypeParams == nil {
					add(x.Name)
				}
			case *ast.TypeAssertExpr:
				if x.Type != nil {
					add(x.Type)
				}
			case *ast.TypeSwitchStmt:
				for _, c := range x.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						add(e)
					}
				}
			}
			return true
		})
	}
	return out
}

// assertedWith names the interfaces of assertions that fn, a method, is
// part of and its receiver implements.
func (st *state) assertedWith(pass *analysis.Pass, fn *types.Func) []string {
	recv := fn.Signature().Recv()
	if recv == nil || types.IsInterface(recv.Type()) {
		return nil
	}
	if st.asserted == nil {
		st.asserted = assertions(pass, st.files)
	}
	t := recv.Type()
	if _, ok := types.Unalias(t).(*types.Pointer); !ok {
		t = types.NewPointer(t)
	}
	var out []string
	for _, a := range st.asserted {
		if hasMethod(a.iface, fn.Name()) && types.Implements(t, a.iface) {
			out = append(out, a.name)
		}
	}
	return out
}

// place is where n is, as file.go:12.
func place(pass *analysis.Pass, n ast.Node) string {
	p := pass.Fset.Position(n.Pos())
	return filepath.Base(p.Filename) + ":" + strconv.Itoa(p.Line)
}

// lateCalls maps the name in each call of files that runs once a context
// may have ended to a clause that says so.
func lateCalls(pass *analysis.Pass, files []*ast.File) map[*ast.Ident]string {
	out := map[*ast.Ident]string{}
	var stack []ast.Node
	visit := func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		stack = append(stack, n)
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := ast.Unparen(call.Fun).(*ast.Ident)
		if sel, isSel := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSel {
			id, ok = sel.Sel, true
		}
		if ok && runsLate(pass, stack) {
			out[id] = "the call at " + place(pass, call) + " runs deferred or once a context has ended"
		}
		return true
	}
	for _, f := range files {
		ast.Inspect(f, visit)
	}
	return out
}

// runsLate reports whether the call atop stack runs once a context may
// have ended: in a select case or after a statement that waits for one, or
// deferred, by itself or in a deferred function literal. A goroutine or a
// callback around it starts afresh.
func runsLate(pass *analysis.Pass, stack []ast.Node) bool {
	fn := innermostFunc(stack)
	if fn < 0 {
		return false
	}
	if earlier(stack[fn:], func(s ast.Stmt) bool { return receivesDone(pass, s) }) {
		return true
	}
	for i := len(stack) - 2; i > 0; i-- {
		switch x := stack[i].(type) {
		case *ast.CommClause:
			if afterFailure(pass, stack, i) {
				return true
			}
		case *ast.DeferStmt:
			// The arguments of the deferred call are worked out at once.
			return i == len(stack)-2 || ast.Node(x.Call.Fun) == stack[i+2]
		case *ast.FuncLit:
			if call, ok := stack[i-1].(*ast.CallExpr); !ok || call.Fun != ast.Expr(x) {
				return false
			}
		case *ast.GoStmt, *ast.FuncDecl:
			return false
		}
	}
	return false
}

// late says which caller of fn runs it once a context may have ended,
// directly or through a function that only passes the call on, or is "".
func (st *state) late(pass *analysis.Pass, fn *types.Func) string {
	u := st.uses[fn]
	if u == nil || st.visiting[fn] {
		return ""
	}
	for _, s := range u.calls {
		if s.late != "" {
			return s.late
		}
	}
	st.visiting[fn] = true
	defer delete(st.visiting, fn)
	for _, s := range u.calls {
		if s.in == nil {
			continue
		}
		if in, ok := pass.TypesInfo.Defs[s.in.Name].(*types.Func); ok {
			if l := st.late(pass, in); l != "" {
				return l
			}
		}
	}
	return ""
}

// handedOver is a type the package hands to a function of another module
// that takes it as iface.
type handedOver struct {
	named *types.Named
	iface *types.Named
}

// handOvers collects what files hand to functions of other modules as an
// interface those declare, unexported ones too: gorm's SetLogger takes its
// logger.
func handOvers(pass *analysis.Pass, files []*ast.File) []handedOver {
	var out []handedOver
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
			if !ok || fn.Pkg() == nil || modrel.Owns(pass, fn.Pkg()) {
				return true
			}
			params := fn.Signature().Params()
			for i, a := range call.Args {
				if i >= params.Len() {
					break
				}
				iface, ok := types.Unalias(params.At(i).Type()).(*types.Named)
				if !ok || !types.IsInterface(iface) || iface.Obj().Pkg() == nil {
					continue
				}
				t := types.Unalias(pass.TypesInfo.TypeOf(a))
				if p, ok := t.(*types.Pointer); ok {
					t = types.Unalias(p.Elem())
				}
				if named, ok := t.(*types.Named); ok && named.Obj().Pkg() == pass.Pkg {
					out = append(out, handedOver{named.Origin(), iface})
				}
			}
			return true
		})
	}
	return out
}

// placeholders are the context fields of the package that a function given
// a context sets from it (Start: c.ctx, c.cancel = context.WithCancel(ctx)).
// A context made from nothing in one before that is a value to hold until
// then, not one work is meant to run under.
func placeholders(pass *analysis.Pass, files []*ast.File) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			decl, ok := d.(*ast.FuncDecl)
			if !ok || decl.Body == nil {
				continue
			}
			ast.Inspect(decl.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for i, l := range as.Lhs {
					sel, ok := l.(*ast.SelectorExpr)
					if !ok || !isContextType(pass.TypesInfo.TypeOf(sel)) || pass.TypesInfo.Selections[sel] == nil {
						continue
					}
					value := valueFor(len(as.Lhs), as.Rhs, i)
					if value == nil || !derivesFromParam(pass, decl, value) {
						continue
					}
					if v, ok := pass.TypesInfo.Selections[sel].Obj().(*types.Var); ok {
						out[v] = true
					}
				}
				return true
			})
		}
	}
	return out
}

// derivesFromParam reports whether e uses a context parameter of decl.
func derivesFromParam(pass *analysis.Pass, decl *ast.FuncDecl, e ast.Expr) bool {
	for _, field := range decl.Type.Params.List {
		for _, id := range field.Names {
			if v := pass.TypesInfo.Defs[id]; v != nil && isContextType(v.Type()) && mentions(pass, e, v) {
				return true
			}
		}
	}
	return false
}
