// Package errtext defines an Analyzer that reports, in non-test code, a
// decision taken on an error's message text: err.Error() given to
// strings.Contains, HasPrefix, HasSuffix, EqualFold, Index, LastIndex or
// Compare against a known text, compared with == or != to one, switched on,
// or matched by a regexp whose pattern is fixed. The text breaks the day
// the producer rewords it, and it cannot see through wrapping. The fix is
// at the boundary: the package that owns the producer translates its error
// once into a sentinel or a typed error, and every consumer matches it with
// errors.Is or errors.As.
//
// A known text is a non-empty string constant or another error's text. When
// it is a sentinel's text (err.Error() == ErrGone.Error()), or a sentinel of
// the package carries it as its message, the finding names that sentinel.
//
// Not reported: a match against a variable (a file name or a user's search
// is looked for in a message, which says nothing of which error it is), a
// comparison with "", which asks whether there is text, a match inside an
// Error or String method, which builds a value's text, test files and
// generated files.
//
// Its second check, dup, is a message declared as a package-level sentinel
// (errors.New or fmt.Errorf of a constant) in two packages: errors.Is
// against one never matches the other. Two packages that do not import each
// other never meet in an analysis pass, so `gosloplint errtext ./...`
// reports it, never the Analyzer.
package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Dup is the check of a sentinel's message declared in another package
// too: `gosloplint errtext` reports it, never the Analyzer, so
// `//gosloplint:ignore errtext:dup` suppresses it at the declaration and
// its baseline key is errtext:dup.
const Dup = "dup"

// Checks are the checks a //gosloplint:ignore errtext directive may name.
// A text match has no check name of its own: it is plain errtext.
var Checks = []string{Dup}

// Analyzer reports decisions taken on an error's text.
var Analyzer = &analysis.Analyzer{
	Name: "errtext",
	Doc: "errtext: report deciding on an error by its message text\n\n" +
		"Reports err.Error() matched by strings.Contains, HasPrefix, HasSuffix, EqualFold, Index, LastIndex or Compare against a constant or another error's text, " +
		"compared with == or != to one, switched on, or matched by a fixed regexp, in non-test code. " +
		"Translate the producer's error once into a sentinel or typed error and match it with errors.Is or errors.As. " +
		"`gosloplint errtext` reports a sentinel message declared in two packages.",
	URL: "https://github.com/chrisrob11/gosloplint#errtext",
	Run: run,
}

// stringFuncs are the funcs of package strings that match an error's text,
// each with whether its text may be either argument (EqualFold, Compare)
// rather than the first only.
var stringFuncs = map[string]bool{
	"Contains": false, "HasPrefix": false, "HasSuffix": false, "Index": false, "LastIndex": false,
	"EqualFold": true, "Compare": true,
}

func run(pass *analysis.Pass) (any, error) {
	own := map[string][]string{}
	for _, s := range Sentinels(pass.Fset, pass.Files, pass.TypesInfo) {
		own[Normalize(s.Message)] = append(own[Normalize(s.Message)], s.Name)
	}
	for _, f := range pass.Files {
		if ast.IsGenerated(f) || testapi.IsTestFile(pass.Fset, f) {
			continue
		}
		c := checker{pass: pass, own: own, texts: textVars(pass.TypesInfo, f)}
		ast.Inspect(f, c.visit)
	}
	return nil, nil
}

// checker reports the text matches of one file.
type checker struct {
	pass *analysis.Pass
	// own maps each normalized message of the package's sentinels to their
	// names.
	own map[string][]string
	// texts are the local variables holding an error's text.
	texts map[*types.Var]*ast.CallExpr
}

func (c checker) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl:
		return !formatter(n)
	case *ast.CallExpr:
		c.call(n)
	case *ast.BinaryExpr:
		if n.Op != token.EQL && n.Op != token.NEQ {
			break
		}
		for _, pair := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
			if c.text(pair[0]) != nil && c.known(pair[1]) {
				c.report(n.OpPos, pair[0], pair[1], "compared with "+n.Op.String())
				break
			}
		}
	case *ast.SwitchStmt:
		if n.Tag != nil && c.text(n.Tag) != nil {
			c.report(n.Switch, n.Tag, nil, "switched on")
		}
	}
	return true
}

// call reports a call of a strings func or a regexp match given an
// error's text.
func (c checker) call(call *ast.CallExpr) {
	fn, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || len(call.Args) < 2 && fn.Signature().Recv() == nil {
		return
	}
	switch fn.Pkg().Path() {
	case "strings":
		either, ok := stringFuncs[fn.Name()]
		if !ok || fn.Signature().Recv() != nil {
			return
		}
		how := "matched by strings." + fn.Name()
		if c.text(call.Args[0]) != nil && c.known(call.Args[1]) {
			c.report(call.Pos(), call.Args[0], call.Args[1], how)
		} else if either && c.text(call.Args[1]) != nil && c.known(call.Args[0]) {
			c.report(call.Pos(), call.Args[1], call.Args[0], how)
		}
	case "regexp":
		if !strings.HasPrefix(fn.Name(), "Match") && !strings.HasPrefix(fn.Name(), "Find") {
			return
		}
		how := "matched by regexp." + fn.Name()
		if fn.Signature().Recv() != nil {
			if !c.fixedRegexp(call.Fun) {
				return
			}
			how = "matched by regexp.Regexp." + fn.Name()
		} else if !c.constant(call.Args[0]) {
			return
		}
		for _, a := range call.Args {
			if c.text(a) != nil {
				c.report(call.Pos(), a, nil, how)
				return
			}
		}
	}
}

// fixedRegexp reports whether fun, a method value re.M, has a receiver
// that is a package-level variable: one compiled once from a fixed
// pattern, not a pattern a caller passed in.
func (c checker) fixedRegexp(fun ast.Expr) bool {
	sel, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v := varOf(c.pass.TypesInfo, sel.X)
	return v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

// report reports the text of e, an error's, matched against other (nil
// when there is none to name), as how says.
func (c checker) report(pos token.Pos, e, other ast.Expr, how string) {
	src := types.ExprString(c.text(e).Fun.(*ast.SelectorExpr).X)
	msg := fmt.Sprintf("the text of %s %s: ", src, how)
	switch name, text := c.sentinelText(other); {
	case name != "":
		msg += fmt.Sprintf("that is the text of %s; match it with errors.Is(%s, %s)", name, src, name)
	case c.carrier(text) != "":
		name := c.carrier(text)
		msg += fmt.Sprintf("%s carries this message; match it with errors.Is(%s, %s)", name, src, name)
	default:
		msg += "translate the producer's error once into a sentinel or typed error, and match it with errors.Is or errors.As"
	}
	c.pass.Report(analysis.Diagnostic{Pos: pos, Message: msg})
}

// sentinelText is, for other, the name of the package-level error
// variable whose text it is (ErrGone.Error()), else "" and the constant
// text it holds, if any.
func (c checker) sentinelText(other ast.Expr) (string, string) {
	if other == nil {
		return "", ""
	}
	if call := c.text(other); call != nil {
		x := call.Fun.(*ast.SelectorExpr).X
		if v := varOf(c.pass.TypesInfo, x); v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
			return types.ExprString(x), ""
		}
		return "", ""
	}
	if !c.constant(other) {
		return "", ""
	}
	return "", constant.StringVal(c.pass.TypesInfo.Types[other].Value)
}

// carrier names the sentinels of the package whose message is text, or
// holds it when it is long enough to say something and three sentinels at
// most hold it; "" when there are none.
func (c checker) carrier(text string) string {
	text = Normalize(text)
	if text == "" {
		return ""
	}
	if names := c.own[text]; len(names) > 0 {
		return strings.Join(names, ", ")
	}
	if len(text) < 6 {
		return ""
	}
	var names []string
	for msg, ns := range c.own {
		if strings.Contains(msg, text) {
			names = append(names, ns...)
		}
	}
	if len(names) == 0 || len(names) > 3 {
		return ""
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// known reports whether e is a text that names an error: a non-empty
// string constant or another error's text.
func (c checker) known(e ast.Expr) bool {
	return c.constant(e) || c.text(e) != nil
}

// constant reports whether e is a non-empty string constant.
func (c checker) constant(e ast.Expr) bool {
	tv, ok := c.pass.TypesInfo.Types[e]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) != ""
}

// text is the Error call whose text e is, either itself or through a local
// variable holding it, or nil.
func (c checker) text(e ast.Expr) *ast.CallExpr {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		v, _ := c.pass.TypesInfo.Uses[id].(*types.Var)
		return c.texts[v]
	}
	if call, ok := e.(*ast.CallExpr); ok && errorCall(c.pass.TypesInfo, call) {
		return call
	}
	return nil
}

// formatter reports whether fd is an Error or String method, func()
// string, which builds a value's text and may inspect another error's.
func formatter(fd *ast.FuncDecl) bool {
	return fd.Recv != nil && (fd.Name.Name == "Error" || fd.Name.Name == "String") &&
		fd.Type.Params.NumFields() == 0 && fd.Type.Results.NumFields() == 1
}

// varOf is the variable e names, plain or qualified by its package, or
// nil.
func varOf(info *types.Info, e ast.Expr) *types.Var {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	v, _ := info.Uses[id].(*types.Var)
	return v
}

// errorType is the universe's error interface.
var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// errorCall reports whether call calls the Error method, func() string, of
// a value implementing error.
func errorCall(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Error" || len(call.Args) != 0 {
		return false
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	sig := s.Type().(*types.Signature)
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), types.Typ[types.String]) {
		return false
	}
	return types.Implements(s.Recv(), errorType)
}

// textVars is the local variables of f defined from an error's text and
// never assigned again or addressed, each with its Error call.
func textVars(info *types.Info, f *ast.File) map[*types.Var]*ast.CallExpr {
	out := map[*types.Var]*ast.CallExpr{}
	def := func(id *ast.Ident, e ast.Expr) {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if v, isVar := info.Defs[id].(*types.Var); isVar && ok && v.Parent() != v.Pkg().Scope() && errorCall(info, call) {
			out[v] = call
		}
	}
	changed := map[*types.Var]bool{}
	use := func(e ast.Expr) {
		if v := varOf(info, e); v != nil {
			changed[v] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				use(l)
				if id, ok := l.(*ast.Ident); ok && n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					def(id, n.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if len(n.Names) == len(n.Values) {
					def(id, n.Values[i])
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				use(n.X)
			}
		case *ast.IncDecStmt:
			use(n.X)
		}
		return true
	})
	for v := range changed {
		delete(out, v)
	}
	return out
}
