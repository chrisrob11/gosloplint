// Package errtemplate defines an Analyzer that checks the fields passed to a
// templated error constructor against the template they fill. It is opt-in:
// with no -ctor it reports nothing.
//
// A table of error templates keyed by code,
//
//	var codes = errcode.Table[Code]{
//		CodeTooLarge: {Name: "too_large", Message: "{size} > {limit} bytes"},
//	}
//
// is filled at each call, codes.New(CodeTooLarge, slog.Int("size", n)). The
// compiler cannot see that "limit" was never passed, or that "sise" was
// misspelt; the error renders with a hole, on an error path nobody tests.
//
// Reported, for each call of the -ctor method (pkg/path.Type.Method) on a
// package-level variable of the same package initialised with a map
// composite literal: when its code argument (-code-arg, default 0) is a
// constant with an entry in that literal, and every variadic argument is a
// field the analyzer can read,
//   - a placeholder of the entry's template with no field of its key;
//   - a field whose key is no placeholder of the template;
//   - a key given twice.
//
// A template is the entry's value when it is a constant string, or the
// constant string of its -field field (default Message) in a keyed struct
// literal, "" when the literal omits it. Placeholders match -placeholder, a
// regular expression whose first group is the key (default
// {name} or {name:verb}); keys in -reserved are filled by the constructor
// itself and are never passed. With -optional set to two characters, such
// as [], a placeholder between them may be left out.
//
// A field is a call of an -attrs constructor (default log/slog's typed
// ones, String through Any) whose key argument is a constant string, or a
// call of a function of the same package whose body is only a return of
// one.
//
// Not reported, because nothing can be known for sure: a call whose code is
// not a constant or has no entry, a template that is not constant, a table
// declared in another package or not as a map literal, fields spread from a
// slice (attrs...), and a field the analyzer cannot read. One unreadable
// field skips the whole call, since it may carry the missing key.
package errtemplate

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// Defaults of the flags.
const (
	DefaultField       = "Message"
	DefaultPlaceholder = `\{([A-Za-z_][A-Za-z0-9_]*)(?::[A-Za-z0-9_]+)?\}`
	DefaultAttrs       = "log/slog.String,log/slog.Int,log/slog.Int64,log/slog.Uint64,log/slog.Float64,log/slog.Bool,log/slog.Duration,log/slog.Time,log/slog.Any"
)

// Settings configures an Analyzer built by New. An empty Field,
// Placeholder or Attrs means its default.
type Settings struct {
	// Ctor is the constructor method, pkg/path.Type.Method. Empty turns the
	// analyzer off.
	Ctor string
	// CodeArg is the index of the code argument.
	CodeArg int
	// Field is the struct field holding an entry's template.
	Field string
	// Placeholder matches a placeholder; its first group is the key.
	Placeholder string
	// Optional is two characters bracketing a segment whose placeholders
	// may be left out, or empty.
	Optional string
	// Reserved are placeholder keys the constructor fills itself.
	Reserved []string
	// Attrs are the field constructors, pkg/path.Func, whose first argument
	// is the key.
	Attrs []string
}

// Validate reports a Ctor that is not pkg/path.Type.Method, a negative
// CodeArg, a Placeholder that does not compile or has no group, and an
// Optional that is not two characters.
func (s Settings) Validate() error {
	if s.Ctor == "" {
		return nil
	}
	i := strings.LastIndex(s.Ctor, "/")
	if strings.Count(s.Ctor[i+1:], ".") != 2 || strings.Contains(s.Ctor, "..") || strings.HasSuffix(s.Ctor, ".") {
		return fmt.Errorf("ctor %q: want pkg/path.Type.Method", s.Ctor)
	}
	if s.CodeArg < 0 {
		return errors.New("code-arg is negative")
	}
	if s.Placeholder != "" {
		re, err := regexp.Compile(s.Placeholder)
		if err != nil {
			return fmt.Errorf("placeholder: %w", err)
		}
		if re.NumSubexp() < 1 {
			return fmt.Errorf("placeholder %q has no group for the key", s.Placeholder)
		}
	}
	if s.Optional != "" && len([]rune(s.Optional)) != 2 {
		return fmt.Errorf("optional %q: want two characters, the open and the close", s.Optional)
	}
	return nil
}

func (s Settings) withDefaults() Settings {
	if s.Field == "" {
		s.Field = DefaultField
	}
	if s.Placeholder == "" {
		s.Placeholder = DefaultPlaceholder
	}
	if len(s.Attrs) == 0 {
		s.Attrs = strings.Split(DefaultAttrs, ",")
	}
	return s
}

// Analyzer checks templated error constructor calls as its flags configure;
// New builds one with explicit settings instead.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns an errtemplate Analyzer configured by s rather than by flags.
// It panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("errtemplate.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlags bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "errtemplate",
		Doc:  "errtemplate: report fields passed to a templated error constructor that do not match its template's placeholders (opt-in)\n\nFor calls of -ctor (pkg/path.Type.Method) on a same-package map literal of templates keyed by code, reports a placeholder with no field, a field with no placeholder, and a key given twice. With no -ctor nothing is reported.",
		URL:  "https://github.com/chrisrob11/gosloplint#errtemplate",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		if s.Ctor == "" {
			return nil, nil
		}
		c := s.withDefaults()
		newChecker(pass, &c).run()
		return nil, nil
	}
	if withFlags {
		a.Flags.StringVar(&s.Ctor, "ctor", "", "the constructor method, pkg/path.Type.Method; empty turns errtemplate off")
		a.Flags.IntVar(&s.CodeArg, "code-arg", 0, "the index of the constructor's code argument")
		a.Flags.StringVar(&s.Field, "field", "", "the struct field holding an entry's template (default "+DefaultField+")")
		a.Flags.StringVar(&s.Placeholder, "placeholder", "", "a regular expression matching a placeholder, its first group the key (default {name} or {name:verb})")
		a.Flags.StringVar(&s.Optional, "optional", "", "two characters bracketing a segment whose placeholders may be left out, such as []")
		a.Flags.Var(listflag.List{Items: &s.Reserved}, "reserved", "comma-separated placeholder keys the constructor fills itself")
		a.Flags.Var(listflag.List{Items: &s.Attrs}, "attrs", "comma-separated field constructors, pkg/path.Func, whose first argument is the key (default log/slog's)")
	}
	return a
}

type checker struct {
	pass    *analysis.Pass
	s       *Settings
	re      *regexp.Regexp
	inits   map[*types.Var]ast.Expr       // package-level variables' initialisers
	helpers map[*types.Func]*ast.CallExpr // same-package funcs returning one field
}

func newChecker(pass *analysis.Pass, s *Settings) *checker {
	c := &checker{pass: pass, s: s, re: regexp.MustCompile(s.Placeholder),
		inits: map[*types.Var]ast.Expr{}, helpers: map[*types.Func]*ast.CallExpr{}}
	for _, f := range pass.Files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				c.recordInits(d)
			case *ast.FuncDecl:
				c.recordHelper(d)
			}
		}
	}
	return c
}

func (c *checker) recordInits(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) != len(vs.Names) {
			continue
		}
		for i, name := range vs.Names {
			if v, ok := c.pass.TypesInfo.Defs[name].(*types.Var); ok {
				c.inits[v] = vs.Values[i]
			}
		}
	}
}

func (c *checker) recordHelper(d *ast.FuncDecl) {
	if d.Body == nil || len(d.Body.List) != 1 {
		return
	}
	ret, ok := d.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return
	}
	call, ok := ast.Unparen(ret.Results[0]).(*ast.CallExpr)
	if !ok {
		return
	}
	if fn, ok := c.pass.TypesInfo.Defs[d.Name].(*types.Func); ok {
		c.helpers[fn] = call
	}
}

func (c *checker) run() {
	for _, f := range c.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				c.check(call)
			}
			return true
		})
	}
}

func (c *checker) check(call *ast.CallExpr) {
	fn, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	if !ok || funcname.Key(fn) != c.s.Ctor || !fn.Signature().Variadic() || call.Ellipsis.IsValid() {
		return
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || c.s.CodeArg >= len(call.Args) {
		return
	}
	tmpl, ok := c.template(sel.X, call.Args[c.s.CodeArg])
	if !ok {
		return
	}
	first := fn.Signature().Params().Len() - 1
	var keys []string
	for _, arg := range call.Args[min(first, len(call.Args)):] {
		k, ok := c.key(arg)
		if !ok {
			return
		}
		keys = append(keys, k)
	}
	required, optional := c.placeholders(tmpl)
	where := types.ExprString(call.Fun)
	for _, p := range required {
		if !slices.Contains(keys, p) {
			c.pass.Reportf(call.Pos(), "%s passes no field %q for its template's placeholder: it renders with a hole. Pass a field keyed %q", where, p, p)
		}
	}
	seen := map[string]bool{}
	for _, k := range keys {
		switch {
		case seen[k]:
			c.pass.Reportf(call.Pos(), "%s passes field %q twice: drop one", where, k)
		case !slices.Contains(required, k) && !slices.Contains(optional, k):
			c.pass.Reportf(call.Pos(), "%s passes field %q, which its template %q has no placeholder for: drop it, or fix its key to the placeholder it fills", where, k, tmpl)
		}
		seen[k] = true
	}
}

// template returns the template recv's table holds for code.
func (c *checker) template(recv, code ast.Expr) (string, bool) {
	cv := c.pass.TypesInfo.Types[code].Value
	if cv == nil {
		return "", false
	}
	var id *ast.Ident
	switch x := ast.Unparen(recv).(type) {
	case *ast.Ident:
		id = x
	default:
		return "", false
	}
	v, ok := c.pass.TypesInfo.Uses[id].(*types.Var)
	if !ok {
		return "", false
	}
	lit, ok := ast.Unparen(c.inits[v]).(*ast.CompositeLit)
	if !ok {
		return "", false
	}
	if _, isMap := c.pass.TypesInfo.TypeOf(lit).Underlying().(*types.Map); !isMap {
		return "", false
	}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if k := c.pass.TypesInfo.Types[kv.Key].Value; k != nil && constant.Compare(k, token.EQL, cv) {
			return c.entryTemplate(kv.Value)
		}
	}
	return "", false
}

// entryTemplate reads an entry's template: a constant string, or the
// -field of a keyed struct literal.
func (c *checker) entryTemplate(e ast.Expr) (string, bool) {
	if s, ok := c.constString(e); ok {
		return s, true
	}
	lit, ok := ast.Unparen(e).(*ast.CompositeLit)
	if !ok {
		return "", false
	}
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return "", false // positional: the field cannot be told
		}
		if id, ok := kv.Key.(*ast.Ident); ok && id.Name == c.s.Field {
			return c.constString(kv.Value)
		}
	}
	return "", true
}

func (c *checker) constString(e ast.Expr) (string, bool) {
	v := c.pass.TypesInfo.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

// key returns the key of the field arg builds.
func (c *checker) key(arg ast.Expr) (string, bool) {
	call, ok := ast.Unparen(arg).(*ast.CallExpr)
	if !ok {
		return "", false
	}
	fn, ok := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	if !ok {
		return "", false
	}
	if body, ok := c.helpers[fn]; ok {
		call = body
		if fn, ok = typeutil.Callee(c.pass.TypesInfo, call).(*types.Func); !ok {
			return "", false
		}
	}
	if !slices.Contains(c.s.Attrs, funcname.Key(fn)) || len(call.Args) == 0 {
		return "", false
	}
	return c.constString(call.Args[0])
}

// placeholders returns tmpl's placeholder keys outside optional segments
// and inside them, less the reserved keys.
func (c *checker) placeholders(tmpl string) (required, optional []string) {
	inside := make([]bool, len(tmpl))
	if r := []rune(c.s.Optional); len(r) == 2 {
		depth := 0
		for i, ch := range tmpl {
			switch ch {
			case r[0]:
				depth++
			case r[1]:
				depth = max(depth-1, 0)
			}
			inside[i] = depth > 0
		}
	}
	for _, m := range c.re.FindAllStringSubmatchIndex(tmpl, -1) {
		if m[2] < 0 {
			continue
		}
		k := tmpl[m[2]:m[3]]
		switch {
		case slices.Contains(c.s.Reserved, k):
		case inside[m[0]]:
			optional = append(optional, k)
		case !slices.Contains(required, k):
			required = append(required, k)
		}
	}
	return required, optional
}
