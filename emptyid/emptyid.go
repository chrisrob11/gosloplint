// Package emptyid defines an Analyzer that reports a guard on an empty
// identifier that turns a dropped ID into silent success.
//
// An empty ID means two things that look the same at the guard: "absent, so
// nothing to do", and "a caller dropped it". A guard that leaves quietly
// turns the second into the first, so a mis-addressed operation reports
// success and the empty value surfaces, if ever, far from where it was lost.
// The fix is to make the guard loud. Checks, each but the first the
// finding's category:
//
//   - the core finding, with no category: in a function with an error
//     result, the guard returns a nil error: an empty ID reported as success.
//     It needs a sign that the ID is required (the doc, a function beside it
//     that returns an error for an empty one, callers that all test it
//     first), or a function asked for an effect (save, delete, enforce);
//     a lookup or a setup step has an answer for an empty value, and nil is it.
//   - fail-open: in a permission check (a function named Allow, Authorize,
//     Permit, Grant, Can... or IsXAllowed, with one bool result that means
//     allowed), the guard returns true: an empty ID granted access.
//   - no-op: in a function with no results whose name promises an effect
//     (save, send, write, publish, ...), the guard returns: the call does
//     nothing and its caller never hears of it.
//
// The guard is read for what it means: ==, len, a switch case, a map entry,
// or one test of several joined by ||, on a parameter: a value the function
// loaded itself is what it found, not what a caller dropped.
//
// Not reported, because it is how Go says "nothing to do": continue; nil
// for a pointer, map, slice or interface with no error beside it; len(x) ==
// 0 on a collection; a guard in a function literal; a bare return from a
// function that removes (Clear, Release, ...), or a nil error from one that
// removes on a condition (clearIfMatches) or takes a missing target as done
// (it reads a NotFound or NotExist); a function whose doc says what an
// empty input means (a no-op, allowed, off, the default), or named Try...
// or Maybe...; id == "" || seen[id]; and a body that reports before
// leaving. Nor, but for fail-open, a guard whose empty value is meant (see
// meantEmpty): a default named beside it, a flag joined to it, all inputs
// empty, a comment saying what empty means; a no-op in a function that
// drops when full, enriches a result it has begun, or records a parsed
// name as a map key; and a nil error from a validator, beside a test that
// the check applies, or before a lookup that passes a missing value the
// same way; nor either of the two on a field other code tests for empty.
//
// An identifier is a name whose last camelCase or snake_case word is in
// -suffixes (default id,ids,key,keys,name), so "valid" and "grid" stay out.
// Files ending in _test.go are skipped.
package emptyid

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// Analyzer reports silent guards on empty identifiers. Its suffixes come from
// the -suffixes flag; New builds one with explicit settings instead.
var Analyzer = newAnalyzer(defaultSuffixes(), true)

// DefaultSuffixes is the default value of the -suffixes flag.
const DefaultSuffixes = "id,ids,key,keys,name"

// Settings configures an Analyzer built by New.
type Settings struct {
	// Suffixes are the final name words that mark an identifier, matched
	// case-insensitively. Empty means DefaultSuffixes.
	Suffixes []string
}

// New returns an emptyid Analyzer configured by s rather than by flags.
func New(s Settings) *analysis.Analyzer {
	list := defaultSuffixes()
	if len(s.Suffixes) > 0 {
		list = suffixList{}
		for _, w := range s.Suffixes {
			list.add(w)
		}
	}
	return newAnalyzer(list, false)
}

func newAnalyzer(list suffixList, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "emptyid",
		Doc:  "emptyid: report a guard on an empty ID that turns a dropped ID into silent success\n\nReports a guard that returns a nil error, and checks fail-open (a permission check returns true) and no-op (a function with no results returns). Reads `if id == \"\"` and its other spellings (len(x) == 0 on a string, a case \"\": clause, a guard joined with && or ||). What counts as an ID is set by -suffixes.",
		URL:  "https://github.com/chrisrob11/gosloplint#emptyid",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		(&checker{pass: pass, suffixes: list}).run()
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(&list, "suffixes",
			"comma-separated final name words that mark an identifier, matched case-insensitively")
	}
	return a
}

func defaultSuffixes() suffixList {
	list := suffixList{}
	_ = list.Set(DefaultSuffixes)
	return list
}

// suffixList is a comma-separated flag value.
type suffixList map[string]bool

func (s *suffixList) String() string {
	var out []string
	for w := range *s {
		out = append(out, w)
	}
	return strings.Join(out, ",")
}

func (s *suffixList) Set(v string) error {
	clear(*s)
	for _, w := range strings.Split(v, ",") {
		s.add(w)
	}
	return nil
}

func (s *suffixList) add(w string) {
	if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
		(*s)[w] = true
	}
}

// checker holds one pass and the suffixes it matches.
type checker struct {
	pass     *analysis.Pass
	suffixes suffixList
	// file is the file being read, for the comments around a guard.
	file *ast.File
}

func (c *checker) run() {
	pass := c.pass
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		c.file = file
		ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
			switch st := n.(type) {
			case *ast.IfStmt:
				c.checkIf(st, c.enclosing(stack))
			case *ast.SwitchStmt:
				c.checkSwitch(st, c.enclosing(stack))
			}
			return true
		})
	}
}

func (c *checker) checkIf(st *ast.IfStmt, fn funcInfo) {
	// An else branch makes the guard a fork, not a silent skip.
	if st.Else != nil {
		return
	}
	name, ok := c.emptyGuard(st.Cond, fn)
	if !ok || c.alreadyDone(st.Cond, name) {
		return
	}
	if check, silent := c.silentExit(fn, st.Body.List); silent && !c.meantEmpty(st, name, check, fn) {
		c.report(st.Pos(), check, c.guarded(st.Cond, name), name, fn)
	}
}

// checkSwitch reports the switch spelling of the same guard: a case "":
// clause on a switch whose tag is an identifier.
func (c *checker) checkSwitch(sw *ast.SwitchStmt, fn funcInfo) {
	if sw.Tag == nil {
		return
	}
	name, ok := c.subject(sw.Tag, fn)
	if !ok {
		return
	}
	for _, cl := range sw.Body.List {
		cc, ok := cl.(*ast.CaseClause)
		if !ok || len(cc.List) != 1 || !isEmptyString(c.pass, cc.List[0]) {
			continue
		}
		if check, silent := c.silentExit(fn, cc.Body); silent {
			c.report(cc.Pos(), check, sw.Tag, name, fn)
		}
	}
}

// report reports a guard under its check's category. Every message starts
// "guard on empty <name> exits silently", which baselines and the plugin's
// tests match on. guarded is the value the guard tests.
func (c *checker) report(pos token.Pos, check string, guarded ast.Expr, name string, fn funcInfo) {
	var msg string
	switch check {
	case nilError:
		g, ok := c.nilErrorFinding(guarded, fn)
		if !ok {
			return
		}
		msg = fmt.Sprintf("guard on empty %s exits silently with a nil error, so a call that lost its ID reports success", name)
		fail := fmt.Sprintf("return an error such as fmt.Errorf(%q)", fn.name+": empty "+name)
		switch {
		case g.unreachable:
			msg += ": every caller tests it first, so drop the guard, or " + fail + " for the next caller that does not"
		case g.required != "":
			msg += ", but " + g.required + ": " + fail
		default:
			if g.sibling != "" {
				msg += ", though " + g.sibling + " returns an error for one"
			}
			msg += fmt.Sprintf(": read %[1]s's callers; if each must have one, %[2]s; if one may pass none (an optional flag, "+
				"a field not set yet), an error would break it, so keep the guard and say in %[1]s's doc comment that an empty %[3]s is a no-op",
				fn.name, fail, name)
		}
	case FailOpen:
		fix := fmt.Sprintf("deny it (return false), or reject it where it is read so it never reaches %s", fn.name)
		if fn.limiter() {
			fix = fmt.Sprintf("check the empty %s like any other, so all calls with none share one bucket, "+
				"or reject it where it is read so it never reaches %s", name, fn.name)
		} else if status, ok := c.writesDenial(fn); ok {
			fix = fmt.Sprintf("deny it as %s's other denials do, writing the response (%s) before it returns false, "+
				"so the client hears why; or reject it where it is read so it never reaches %s", fn.name, status, fn.name)
		}
		msg = fmt.Sprintf("guard on empty %s exits silently by granting permission, so %s lets every call with no %s "+
			"through unchecked: %s", name, fn.name, name, fix)
	default:
		msg = fmt.Sprintf("guard on empty %s exits silently: %s returns early and tells no one, so a caller that lost "+
			"the ID never learns the call did nothing: log it, return an error, or validate the ID at the caller and drop the guard; "+
			"if a caller may pass none, say in the doc comment that an empty %s is a no-op", name, fn.name, name)
		if fn.limiter() {
			msg = fmt.Sprintf("guard on empty %s exits silently: %s counts nothing for a call with no %s, so such calls are never "+
				"limited: have it and the limiter's check, the method that allows or denies, both use one shared key for an empty %s, "+
				"as counting here alone limits nothing if the check lets the empty one through; or reject it where it is read", name, fn.name, name, name)
		}
	}
	c.pass.Report(analysis.Diagnostic{Pos: pos, Category: check, Message: msg})
}

// guarded is the value cond tests for emptiness under name.
func (c *checker) guarded(cond ast.Expr, name string) ast.Expr {
	var found ast.Expr
	ast.Inspect(cond, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && found == nil {
			if v := c.emptied(e); v != nil {
				if n, ok := exprName(v); ok && n == name {
					found = v
				}
			}
		}
		return found == nil
	})
	return found
}

// writesDenial reports whether fn is given an http.ResponseWriter, and
// the status its other denials write: the first http.Status constant of
// 400 or more in its body, http.StatusForbidden when none. A denial that
// returns false without writing leaves the client with no answer.
func (c *checker) writesDenial(fn funcInfo) (string, bool) {
	writer := false
	for p := range fn.sig.Params().Variables() {
		if n, ok := types.Unalias(p.Type()).(*types.Named); ok && n.Obj().Pkg() != nil &&
			n.Obj().Pkg().Path() == "net/http" && n.Obj().Name() == "ResponseWriter" {
			writer = true
		}
	}
	if !writer || fn.body == nil {
		return "", false
	}
	status := "http.StatusForbidden"
	ast.Inspect(fn.body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || status != "http.StatusForbidden" {
			return status == "http.StatusForbidden"
		}
		k, ok := c.pass.TypesInfo.Uses[sel.Sel].(*types.Const)
		if ok && k.Pkg() != nil && k.Pkg().Path() == "net/http" && strings.HasPrefix(k.Name(), "Status") {
			if v, exact := constant.Int64Val(k.Val()); exact && v >= 400 {
				status = "http." + k.Name()
			}
		}
		return true
	})
	return status, true
}

// emptyGuard reports whether cond tests an identifier for emptiness, either
// alone or as one operand of && or ||, and returns the identifier's name.
func (c *checker) emptyGuard(cond ast.Expr, fn funcInfo) (string, bool) {
	switch e := cond.(type) {
	case *ast.ParenExpr:
		return c.emptyGuard(e.X, fn)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LAND, token.LOR:
			if name, ok := c.emptyGuard(e.X, fn); ok {
				return name, true
			}
			return c.emptyGuard(e.Y, fn)
		case token.EQL:
			return c.equalityGuard(e, fn)
		default:
			return "", false
		}
	}
	return "", false
}

// equalityGuard reads x == "" and len(x) == 0, in either operand order. A
// len test counts only on a string or a []byte, the spellings of one ID: an
// empty slice or map of IDs is nothing to do, and returning early on it is
// how Go says so.
func (c *checker) equalityGuard(bin *ast.BinaryExpr, fn funcInfo) (string, bool) {
	pass := c.pass
	for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		subj, other := pair[0], pair[1]
		switch {
		case isEmptyString(pass, other):
			if name, ok := c.subject(subj, fn); ok {
				return name, true
			}
		case isZero(pass, other):
			if arg, ok := lenArg(pass, subj); ok && oneValue(pass.TypesInfo.TypeOf(arg)) {
				if name, ok := c.subject(arg, fn); ok {
					return name, true
				}
			}
		}
	}
	return "", false
}

// subject names e and reports whether that name looks like an identifier
// read from one of fn's parameters.
func (c *checker) subject(e ast.Expr, fn funcInfo) (string, bool) {
	name, ok := exprName(e)
	if !ok || !c.looksLikeIdentifier(name) || !c.fromParam(e, fn) {
		return "", false
	}
	return name, true
}

// fromParam reports whether e is read from one of fn's parameters, as id,
// req.UserID, m["key"] or s.ID(). A value the function computed or loaded
// (a config field, a lookup result, an environment variable) is what the
// function found, and empty is often a legitimate state of it: no caller
// dropped anything.
func (c *checker) fromParam(e ast.Expr, fn funcInfo) bool {
	id := rootIdent(e)
	if id == nil || fn.sig == nil {
		return false
	}
	obj := c.pass.TypesInfo.Uses[id]
	params := fn.sig.Params()
	for i := range params.Len() {
		if params.At(i) == obj {
			return true
		}
	}
	return false
}

// rootIdent returns the name an expression is read from: x in x, x.y,
// x.f(), x[i].
func rootIdent(e ast.Expr) *ast.Ident {
	switch v := e.(type) {
	case *ast.Ident:
		return v
	case *ast.SelectorExpr:
		return rootIdent(v.X)
	case *ast.CallExpr:
		return rootIdent(v.Fun)
	case *ast.IndexExpr:
		return rootIdent(v.X)
	case *ast.ParenExpr:
		return rootIdent(v.X)
	}
	return nil
}

// alreadyDone reports whether cond joins the empty test with || to a map
// lookup keyed by the same ID (id == "" || seen[id]): the guard is an
// idempotent "nothing left to do", and an empty key would only pollute the
// map.
func (c *checker) alreadyDone(cond ast.Expr, name string) bool {
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	return ok && bin.Op == token.LOR && c.keysMap(bin, name)
}

// keysMap reports whether n indexes a map with the value named name.
func (c *checker) keysMap(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		ix, ok := n.(*ast.IndexExpr)
		if !ok || found {
			return !found
		}
		if _, isMap := c.pass.TypesInfo.TypeOf(ix.X).Underlying().(*types.Map); isMap {
			key, ok := exprName(ix.Index)
			found = ok && key == name
		}
		return !found
	})
	return found
}

// lenArg returns x from a call to the builtin len(x).
func lenArg(pass *analysis.Pass, e ast.Expr) (ast.Expr, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return nil, false
	}
	id, ok := call.Fun.(*ast.Ident)
	if !ok {
		return nil, false
	}
	b, ok := pass.TypesInfo.Uses[id].(*types.Builtin)
	if !ok || b.Name() != "len" {
		return nil, false
	}
	return call.Args[0], true
}

// oneValue reports whether t is a string or a []byte: one ID, not a
// collection of them.
func oneValue(t types.Type) bool {
	if t == nil {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString != 0
	case *types.Slice:
		b, ok := u.Elem().Underlying().(*types.Basic)
		return ok && b.Kind() == types.Byte
	}
	return false
}

// isEmptyString reports whether e is a constant empty string, as a literal
// or a named constant.
func isEmptyString(pass *analysis.Pass, e ast.Expr) bool {
	v := pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.String && constant.StringVal(v) == ""
}

// isZero reports whether e is the constant integer 0.
func isZero(pass *analysis.Pass, e ast.Expr) bool {
	v := pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.Int && constant.Sign(v) == 0
}

// exprName renders x, x.y, f().y and m["k"] as a name. A map entry with a
// string-literal key is named by the key, which says what was guarded; any
// other index falls back to the container.
func exprName(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name, true
	case *ast.SelectorExpr:
		if base, ok := exprName(v.X); ok {
			return base + "." + v.Sel.Name, true
		}
		return v.Sel.Name, true
	case *ast.CallExpr:
		return exprName(v.Fun)
	case *ast.IndexExpr:
		if lit, ok := v.Index.(*ast.BasicLit); ok && lit.Kind == token.STRING && len(lit.Value) > 2 {
			return lit.Value[1 : len(lit.Value)-1], true
		}
		return exprName(v.X)
	case *ast.ParenExpr:
		return exprName(v.X)
	}
	return "", false
}

// looksLikeIdentifier reports whether the final word of name is one of the
// configured suffixes.
func (c *checker) looksLikeIdentifier(name string) bool {
	words := camel.Words(name)
	return len(words) > 0 && c.suffixes[strings.ToLower(words[len(words)-1])]
}
