package emptyid

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// nilGuard is what the code says about an empty value a guard turns into a
// nil error, which decides the fix: an error is safe to return only where
// no caller can mean the empty value.
type nilGuard struct {
	// required says why an empty value is never legitimate, as the clause
	// that follows "but"; "" when nothing in the package says so.
	required string
	// sibling names a function beside this one that returns an error for an
	// empty value, "" for none: worth saying, but this one's callers may
	// still pass none (attach with no session name takes the default, where
	// resurrect needs one).
	sibling string
	// unreachable is set when every caller tests the value first, so no
	// call the guard answers is left.
	unreachable bool
}

// nilErrorFinding judges the guard on guarded, of fn, and reports
// whether it is worth a finding: the package shows that an empty value is a
// mistake, here or in a function beside it, or fn was asked for an effect and answers that it happened.
// Anything else (a lookup, a check, a setup step) has an answer for an empty
// value, "nothing found" or "nothing to check", and nil is how it gives it.
func (c *checker) nilErrorFinding(guarded ast.Expr, fn funcInfo) (nilGuard, bool) {
	var g nilGuard
	if fn.refusesEmpty() {
		g.required = fn.name + "'s doc comment says an empty one is not allowed"
	}
	if p := c.param(guarded, fn); p != nil {
		g.sibling = c.refusingSibling(p, fn)
		g.unreachable = c.callersCheck(p, fn)
	}
	return g, g.required != "" || g.sibling != "" || g.unreachable || fn.removes() || fn.promisesEffect() || fn.stores()
}

// stores reports whether the function's name says it puts a value under an
// ID or enforces a rule on it, beside effectVerbs, which a function with no
// results is held to: one with an error result can say the value went
// nowhere, or that the rule was never checked.
func (fn funcInfo) stores() bool {
	words := camel.Words(fn.name)
	return len(words) > 0 && slices.Contains([]string{"put", "set", "add", "enforce", "authorize", "authorise", "require"}, strings.ToLower(words[0]))
}

// refusesEmpty reports whether the doc says an empty value is an error, in
// one clause: "a 404 is nil rather than an error, so each read maps its own
// empty answer onto it" does not.
func (fn funcInfo) refusesEmpty() bool {
	return slices.ContainsFunc(clauseEnd.Split(strings.ToLower(fn.doc), -1), func(s string) bool {
		return (emptyWord.MatchString(s) || strings.Contains(s, `""`)) && refusal(s) && !noError.MatchString(s)
	})
}

var (
	clauseEnd = regexp.MustCompile(`[.,;:]`)
	// noError matches a clause that says there is no error.
	noError = regexp.MustCompile(`\b(not|no|never|without|rather than|instead of) (an |any )?error`)
)

// refusal reports whether s, a sentence about an empty value, says it is an
// error.
func refusal(s string) bool {
	return slices.ContainsFunc([]string{"not allowed", "disallowed", "must not", "error", "invalid"}, func(w string) bool {
		return strings.Contains(s, w)
	})
}

// ifRequested matches the ways a doc comment says a step is taken only when
// its input is there: "adds the parent edge, if requested".
var ifRequested = regexp.MustCompile(`\b(if|when) (requested|given|set|present|provided|configured|supplied)\b`)

// param is the parameter of fn that e is, trimmed or not, or nil for a
// field or anything else read from one.
func (c *checker) param(e ast.Expr, fn funcInfo) *types.Var {
	id, ok := untrimmed(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := c.pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || paramIndex(fn.sig, v) < 0 {
		return nil
	}
	return v
}

// untrimmed is x of strings.TrimSpace(x), else e.
func untrimmed(e ast.Expr) ast.Expr {
	e = ast.Unparen(e)
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 1 {
		if name, ok := exprName(call.Fun); ok && name == "strings.TrimSpace" {
			return ast.Unparen(call.Args[0])
		}
	}
	return e
}

func paramIndex(sig *types.Signature, v *types.Var) int {
	for i := range sig.Params().Len() {
		if sig.Params().At(i) == v {
			return i
		}
	}
	return -1
}

// refusingSibling names a function beside fn, a method of the same type or,
// for a function and a parameter named in two words or more (accountID, not
// id), another function of the package, that returns an error when its
// parameter of p's name is empty: the ID is required there, so a call that
// lost it fails in one and reports success in the other.
func (c *checker) refusingSibling(p *types.Var, fn funcInfo) string {
	if fn.recv == "" && len(camel.Words(p.Name())) < 2 {
		return ""
	}
	for decl := range c.funcs() {
		if decl.Body == fn.body || decl.Body == nil {
			continue
		}
		recv := ""
		if decl.Recv != nil && len(decl.Recv.List) == 1 {
			recv = recvName(decl.Recv.List[0].Type)
		}
		obj, ok := c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
		if !ok || recv != fn.recv {
			continue
		}
		sibling := funcInfo{name: decl.Name.Name, sig: obj.Signature(), body: decl.Body}
		for _, s := range decl.Body.List {
			st, ok := s.(*ast.IfStmt)
			if ok && c.refuses(st, p.Name(), sibling) {
				return sibling.name
			}
		}
	}
	return ""
}

// refuses reports whether st returns an error when fn's parameter called
// name is empty, whatever else is.
func (c *checker) refuses(st *ast.IfStmt, name string, fn funcInfo) bool {
	if len(st.Body.List) == 0 {
		return false
	}
	ret, ok := st.Body.List[len(st.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) == 0 {
		return false
	}
	last := ret.Results[len(ret.Results)-1]
	results := fn.sig.Results()
	if c.pass.TypesInfo.Types[last].IsNil() || results.Len() == 0 || !isError(results.At(results.Len()-1).Type()) {
		return false
	}
	return slices.ContainsFunc(chain(st.Cond, token.LOR), func(e ast.Expr) bool {
		v := c.param(c.emptied(e), fn)
		return v != nil && v.Name() == name
	})
}

// emptied is x of a test x == "" or len(x) == 0, else nil.
func (c *checker) emptied(e ast.Expr) ast.Expr {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || bin.Op != token.EQL {
		return nil
	}
	return c.againstEmpty(bin)
}

// againstEmpty is the value bin compares with "", or whose len it compares
// with 0; nil when it does neither.
func (c *checker) againstEmpty(bin *ast.BinaryExpr) ast.Expr {
	for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		if isEmptyString(c.pass, pair[1]) {
			return pair[0]
		}
		if arg, ok := lenArg(c.pass, pair[0]); ok && isZero(c.pass, pair[1]) {
			return arg
		}
	}
	return nil
}

// funcs are the functions declared in the package's files but its tests.
func (c *checker) funcs() func(yield func(*ast.FuncDecl) bool) {
	return func(yield func(*ast.FuncDecl) bool) {
		for _, f := range c.pass.Files {
			if strings.HasSuffix(c.pass.Fset.File(f.Pos()).Name(), "_test.go") {
				continue
			}
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && !yield(fd) {
					return
				}
			}
		}
	}
}

// callersCheck reports whether fn is unexported and every use of it in the
// package is a call made after the value handed to p was tested for
// emptiness, or of a constant that is not empty.
func (c *checker) callersCheck(p *types.Var, fn funcInfo) bool {
	if fn.obj == nil || ast.IsExported(fn.name) {
		return false
	}
	at, calls, checked := paramIndex(fn.sig, p), 0, 0
	for _, f := range c.pass.Files {
		if strings.HasSuffix(c.pass.Fset.File(f.Pos()).Name(), "_test.go") {
			continue
		}
		ast.PreorderStack(f, nil, func(n ast.Node, stack []ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if c.pass.TypesInfo.Uses[n] == fn.obj {
					calls++
				}
			case *ast.CallExpr:
				if c.callee(n) == fn.obj && at < len(n.Args) && c.tested(n.Args[at], append(slices.Clone(stack), n)) {
					checked++
				}
			}
			return true
		})
	}
	return calls > 0 && calls == checked
}

// callee is the declared function call calls, or nil.
func (c *checker) callee(call *ast.CallExpr) types.Object {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return c.pass.TypesInfo.Uses[f]
	case *ast.SelectorExpr:
		return c.pass.TypesInfo.Uses[f.Sel]
	}
	return nil
}

// tested reports whether arg, an argument of the call at the end of stack,
// cannot be empty there: it is a constant that is not, the call is in the
// body of an if arg != "", or it follows an if arg == "" that leaves.
func (c *checker) tested(arg ast.Expr, stack []ast.Node) bool {
	if v := c.pass.TypesInfo.Types[arg].Value; v != nil {
		return !isEmptyString(c.pass, arg)
	}
	name, ok := exprName(arg)
	if !ok {
		return false
	}
	same := func(e ast.Expr) bool {
		if e == nil {
			return false
		}
		n, ok := exprName(untrimmed(e))
		return ok && n == name
	}
	for i := len(stack) - 2; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.IfStmt:
			if n.Body == stack[i+1] && slices.ContainsFunc(chain(n.Cond, token.LAND), func(e ast.Expr) bool {
				bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
				return ok && bin.Op == token.NEQ && same(c.againstEmpty(bin))
			}) {
				return true
			}
		case *ast.BlockStmt:
			for _, s := range n.List {
				if s == stack[i+1] {
					break
				}
				st, ok := s.(*ast.IfStmt)
				if ok && leaves(st.Body) && slices.ContainsFunc(chain(st.Cond, token.LOR), func(e ast.Expr) bool { return same(c.emptied(e)) }) {
					return true
				}
			}
		}
	}
	return false
}

// leaves reports whether body ends by returning, or by leaving its loop's
// turn.
func leaves(body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return false
	}
	switch s := body.List[len(body.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.CONTINUE || s.Tok == token.BREAK
	}
	return false
}
