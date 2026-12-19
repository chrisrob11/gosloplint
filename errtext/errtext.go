// Package errtext defines an Analyzer that reports, in non-test code, a
// decision taken on an error's message text: err.Error() given to
// strings.Contains, HasPrefix, HasSuffix, EqualFold, Index, LastIndex or
// Compare against a known text, compared with == or != to one, switched on,
// or matched by a regexp whose pattern is fixed. The text breaks the day
// the producer rewords it, and it cannot see through wrapping.
//
// A known text is a non-empty string constant or another error's text. The
// finding names the fix that fits it, the first of:
//
//   - an error of the module or a dependency carries the text: a
//     sentinel's text (err.Error() == ErrGone.Error()), or the message of
//     a sentinel of the package or of a package it imports outside the
//     standard library (read from the fact errtext exports for each
//     package). The finding names the errors.Is call to write;
//   - this module builds the text, by errors.New, fmt.Errorf, a wrapper
//     passing its first parameter on to them (errfmt.Errorf, marked by
//     the fact Builder), another call returning an error given it as a
//     constant (plainError("budget_exhausted")) or an Error method, here
//     or in a package of the module; in the package itself, whole words of
//     a format with verbs count. A text of one or two words, or an error
//     from another module, needs proof (see ownWording). The fix is at the
//     producer, a sentinel or error type;
//   - the package imports the AWS SDK and the text is a CamelCase error
//     code: smithy.APIError carries it, matched with errors.As and
//     ErrorCode;
//   - the error comes from the Kubernetes or Docker client, whose
//     predicate reports the case the text names (apierrors.IsNotFound,
//     client.IsErrConnectionFailed);
//   - the standard library carries the whole text: a sentinel's message
//     (or its message after its package's prefix, for a text of four
//     words or more), or a text with no errors.New behind it ("connection
//     refused" is syscall.ECONNREFUSED);
//   - nothing does (another program's wording, or a package's that has no
//     sentinel): the check fragile, whose fix is one named helper,
//     func isConnRefused(err error) bool, called everywhere.
//
// Not reported: a match against a variable (a file name or a user's search
// is looked for in a message, which says nothing of which error it is), a
// comparison with "", which asks whether there is text, two errors' texts
// compared with each other, a regexp that pulls submatches out of the
// text or their place in it (data, not a decision on which error it is), a
// match inside an Error or String method, which builds a value's text, a
// match that is a fallback to errors.Is or errors.As on the same error (in
// one || chain with it, or right after an if on it that returns), a fragile
// match inside such a helper (see classifier), a fragile match against
// constants of the package alone (its own wording, declared once), test
// files and generated files.
//
// Its second check, dup, is a message declared as a package-level sentinel
// (errors.New or fmt.Errorf of a constant) in two packages: errors.Is
// against one never matches the other. Of a generic message, four words or
// fewer, an unexported sentinel is not a dup of one its errors never meet,
// nor are two exported ones of public packages that no package matches
// together. Two packages that do not import each other never meet in an analysis
// pass, so `gosloplint errtext ./...` reports it, never the Analyzer.
package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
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

// Fragile is the check of a text that no sentinel or error type carries
// and this module does not build: the match belongs in one named helper.
const Fragile = "fragile"

// Checks are the checks a //gosloplint:ignore errtext directive may name.
// A text that an error carries, or that this module builds, has no check
// name of its own: it is plain errtext.
var Checks = []string{Dup, Fragile}

// Analyzer reports decisions taken on an error's text.
var Analyzer = &analysis.Analyzer{
	Name: "errtext",
	Doc: "errtext: report deciding on an error by its message text\n\n" +
		"Reports err.Error() matched by strings.Contains, HasPrefix, HasSuffix, EqualFold, Index, LastIndex or Compare against a constant or another error's text, " +
		"compared with == or != to one, switched on, or matched by a fixed regexp, in non-test code. " +
		"It names the sentinel or error to match with errors.Is or errors.As when one carries the text, or the producer in this module that should declare one; " +
		"a text nothing carries is the check fragile, whose fix is one named helper. " +
		"`gosloplint errtext` reports a sentinel message declared in two packages.",
	URL:       "https://github.com/chrisrob11/gosloplint#errtext",
	Run:       run,
	FactTypes: []analysis.Fact{new(Messages), new(Builder)},
}

// stringFuncs are the funcs of package strings that match an error's text,
// each with whether its text may be either argument (EqualFold, Compare)
// rather than the first only.
var stringFuncs = map[string]bool{
	"Contains": false, "HasPrefix": false, "HasSuffix": false, "Index": false, "LastIndex": false,
	"EqualFold": true, "Compare": true,
}

func run(pass *analysis.Pass) (any, error) {
	e := newEnv(pass)
	for _, f := range pass.Files {
		if ast.IsGenerated(f) || testapi.IsTestFile(pass.Fset, f) {
			continue
		}
		c := checker{env: e, pass: pass, qual: qualifier(f), texts: textVars(pass.TypesInfo, f)}
		c.fallback = c.fallbacks(f)
		ast.Inspect(f, c.visit)
	}
	return nil, nil
}

// checker reports the text matches of one file.
type checker struct {
	*env
	pass *analysis.Pass
	// qual names a package as the file does.
	qual func(*types.Package) string
	// texts are the local variables holding an error's text.
	texts map[*types.Var]*ast.CallExpr
	// fallback are the texts matched as a fallback to errors.Is or
	// errors.As.
	fallback map[ast.Expr]bool
	// helper is the classifier the node visited sits in, if any.
	helper *ast.FuncDecl
	// fn is the function the node visited sits in, if any.
	fn *ast.FuncDecl
	// partial is set while the match reported looks for the text inside
	// the error's (strings.Contains, Index, a prefix or suffix), not for
	// the whole of it.
	partial bool
	// returned are the package-level error variables the branch the match
	// reported guards returns, by name as the file writes them.
	returned map[string]bool
}

func (c *checker) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl:
		c.helper, c.fn = nil, n
		if c.classifier(n) {
			c.helper = n
		}
		return !formatter(n)
	case *ast.CallExpr:
		c.call(n)
	case *ast.BinaryExpr:
		if n.Op != token.EQL && n.Op != token.NEQ {
			break
		}
		for _, pair := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
			if c.text(pair[0]) != nil && c.known(pair[1]) {
				c.report(n.OpPos, pair[0], []ast.Expr{pair[1]}, "compared with "+n.Op.String())
				break
			}
		}
	case *ast.SwitchStmt:
		if n.Tag != nil && c.text(n.Tag) != nil {
			var cases []ast.Expr
			for _, cl := range n.Body.List {
				cases = append(cases, cl.(*ast.CaseClause).List...)
			}
			c.report(n.Switch, n.Tag, cases, "switched on")
		}
	}
	return true
}

// call reports a call of a strings func or a regexp match given an
// error's text.
func (c *checker) call(call *ast.CallExpr) {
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
			c.report(call.Pos(), call.Args[0], call.Args[1:2], how)
		} else if either && c.text(call.Args[1]) != nil && c.known(call.Args[0]) {
			c.report(call.Pos(), call.Args[1], call.Args[0:1], how)
		}
	case "regexp":
		if !strings.HasPrefix(fn.Name(), "Match") && !strings.HasPrefix(fn.Name(), "Find") || extracts(fn.Name()) {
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

// extracts reports whether the regexp func or method name pulls pieces out
// of the text (FindAllString, FindStringSubmatch) rather than asking
// whether it matches, or where they lie in it (FindStringIndex, to cut the
// text there): a path out of a tool's output is data, not a guess at which
// error it is.
func extracts(name string) bool {
	return strings.HasPrefix(name, "FindAll") || strings.Contains(name, "Submatch") || strings.Contains(name, "Index")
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

// The fixes a finding names when no error carries its text.
const (
	translate = "translate the producer's error once into a sentinel or typed error, and match it with errors.Is or errors.As"
	atBuilder = " builds this text: declare a sentinel or error type there, return it (wrapped with %w), and match it with errors.Is or errors.As"
	// elsewhere follows atBuilder when the error may have another source.
	elsewhere = ". The error matched is not shown to come from there alone, and another producer (the OS, a library, a subprocess) " +
		"may use the same words: keep the text match beside the new one for those"
	toHelper = "no sentinel or error type in sight carries this text, so each match is a guess at wording that may change: " +
		"if the producer's error type has a code or status that says the same, match that with errors.As; else put the match in one " +
		"named helper, such as func isConnRefused(err error) bool, and call that everywhere " +
		"(if this module builds the error, declare a sentinel where it does instead)"
)

// report reports the text of e, an error's, matched against others (the
// case values of a switch; none for a regexp), as how says, with the fix
// that fits: the error that carries the text, the producer in this module,
// the client library's predicate, or, as the check fragile, a named
// helper. A fallback to errors.Is or errors.As is not reported, nor a
// fragile match inside a helper or against named constants alone, a
// wording declared once, as a wire message the code that sends it and the
// code that matches it share.
func (c *checker) report(pos token.Pos, e ast.Expr, others []ast.Expr, how string) {
	if c.fallback[e] || c.textsAlone(others) || c.markupOnly(others) {
		return
	}
	src := source(c.text(e))
	c.partial = strings.HasPrefix(how, "matched by strings.") && !strings.HasSuffix(how, "EqualFold") &&
		!strings.HasSuffix(how, "Compare")
	c.returned = c.returnedBy(pos)
	fix, fragile := c.fix(c.text(e), src, others)
	if fragile && (c.helper != nil && c.helper.Pos() <= pos && pos < c.helper.End() || c.namedConstants(others)) {
		return
	}
	d := analysis.Diagnostic{Pos: pos, Message: fmt.Sprintf("the text of %s %s: %s", src, how, fix)}
	if fragile {
		d.Category = Fragile
	}
	c.pass.Report(d)
}

// markupOnly reports whether others are each a string constant of one
// character or of markup (strings.Contains(message, "<")): a test of what
// the text looks like, not of which error it is.
func (c *checker) markupOnly(others []ast.Expr) bool {
	return len(others) > 0 && !slices.ContainsFunc(others, func(o ast.Expr) bool {
		return !c.constant(o) || !markup(constant.StringVal(c.pass.TypesInfo.Types[o].Value))
	})
}

// textsAlone reports whether others are each another error's text, none a
// package-level sentinel's: two errors' texts compared with each other, to
// merge or deduplicate them, name no error to match with errors.Is.
func (c *checker) textsAlone(others []ast.Expr) bool {
	for _, o := range others {
		call := c.text(o)
		if call == nil {
			return false
		}
		if v := varOf(c.pass.TypesInfo, call.Fun.(*ast.SelectorExpr).X); v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
			return false
		}
	}
	return len(others) > 0
}

// namedConstants reports whether others are package-level constants of
// the package, each of them: its own wording, declared once. A constant of
// another package is that package's wording, which it should carry in a
// sentinel instead.
func (c *checker) namedConstants(others []ast.Expr) bool {
	for _, o := range others {
		k, ok := c.pass.TypesInfo.Uses[identOf(o)].(*types.Const)
		if !ok || k.Pkg() != c.pass.Pkg || k.Parent() != k.Pkg().Scope() {
			return false
		}
	}
	return len(others) > 0
}

// fix is the fix for the text of the error call reads, src, matched
// against others, and whether it is fragile. An error of this module's
// own wording, or of a sentinel outside the standard library, comes
// first; then this module's producer; then a client library's predicate
// on where the error comes from; then a standard library error that
// carries the whole text.
func (c *checker) fix(call *ast.CallExpr, src string, others []ast.Expr) (string, bool) {
	var texts []string
	for _, o := range others {
		if call := c.text(o); call != nil {
			x := call.Fun.(*ast.SelectorExpr).X
			if v := varOf(c.pass.TypesInfo, x); v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
				name := types.ExprString(x)
				return fmt.Sprintf("that is the text of %s; match it with errors.Is(%s, %s)", name, src, name), false
			}
		} else if c.constant(o) {
			texts = append(texts, constant.StringVal(c.pass.TypesInfo.Types[o].Value))
		}
	}
	if len(others) > 0 && len(texts) == 0 {
		return translate, false
	}
	carried := func(std bool) string {
		for _, t := range texts {
			if std && c.partial && strings.Contains(Normalize(t), "eof") && !c.readPath(call) {
				continue
			}
			_, own := c.ownWording(call, t)
			if name, match := c.alternative(t, c.qual, std, own); name != "" && !c.returned[name] {
				verb := "carries"
				if strings.Contains(name, " or ") {
					verb = "carry"
				}
				return fmt.Sprintf("%s %s this message; match it with %s", name, verb, fmt.Sprintf(match, src))
			}
		}
		return ""
	}
	if msg := carried(false); msg != "" {
		return msg, false
	}
	for _, t := range texts {
		if c.foreign(c.originFunc(call)) {
			break
		}
		if msg := c.carriedBy(src, t, c.qual); msg != "" {
			return msg, false
		}
	}
	for _, t := range texts {
		if own, _ := c.ownWording(call, t); !own || c.translates(t) {
			continue
		}
		where := c.builder(t)
		if where == nil {
			continue
		}
		fix := "package " + where.Path() + atBuilder
		if where == c.pass.Pkg {
			fix = "this package" + atBuilder
		}
		if !c.comesFrom(call, where, t) {
			fix += elsewhere
		}
		return fix, false
	}
	for _, t := range texts {
		if msg := c.awsCode(src, t); msg != "" {
			return msg, false
		}
	}
	for _, t := range texts {
		if msg := c.predicate(call, src, t); msg != "" {
			return msg, false
		}
	}
	if msg := carried(true); msg != "" {
		return msg, false
	}
	for _, t := range texts {
		if msg := typedText(src, t); msg != "" {
			return msg, true
		}
	}
	return toHelper, true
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
