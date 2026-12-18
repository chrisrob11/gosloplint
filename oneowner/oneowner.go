// Package oneowner defines an Analyzer that reports a decision made outside
// the package that owns it. It is opt-in: with no rules it reports nothing.
//
// Some values mean something only to one package: an error code's retry
// class, a status's next state, a protocol's raw numbers. When other
// packages branch on them too, the meaning is decided in several places
// that drift apart, and a new value is handled in some and not others. The
// owner should answer the question (IsRetryable(code)), and everyone else
// should ask it.
//
// Each rule names one decision form and the owner directories (module
// relative globs of whole segments, /... for a subtree) where it may be
// made:
//
//   - type=pkg/path.Type: a switch whose tag is of that named type with a
//     constant case, or an == or != between a value of that type and a
//     constant. The package declaring the type is always an owner.
//   - ints=N,N,... subject=word: an == or != between a constant integer in
//     the set and an expression whose name ends in the camelCase or
//     snake_case word subject (code, errCode, err.Code()), or a switch on
//     such an expression with a case in the set. The subject keeps numbers
//     that are not codes, an OID or a port that happens to equal one, out.
//
// Reported, in non-test, non-generated files of packages outside a rule's
// owners: each decision that rule describes.
//
// Not reported: tests, which assert on values rather than decide with them;
// a comparison of two variables; passing or storing a constant; a table
// (map or slice literal) of the values; a type switch.
//
// The -rules flag holds rules separated by ";", each of space-separated
// key=value fields:
//
//	type=example.com/m/errs.Code owners=internal/errs/...;ints=1007,1020 subject=code owners=internal/store/...
package oneowner

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
	"github.com/chrisrob11/gosloplint/internal/dirglob"
	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// Rule is one decision and where it may be made. Exactly one of Type and
// Ints is set.
type Rule struct {
	// Type is a named type, pkg/path.Type, whose constants are decided on.
	Type string
	// Ints are raw integer values decided on, compared with an expression
	// whose name ends in the word Subject.
	Ints    []int64
	Subject string
	// Owners are the module-relative directory globs where the decision
	// may be made.
	Owners []string
}

// Settings configures an Analyzer built by New.
type Settings struct {
	Rules []Rule
}

// Validate reports a rule with neither or both forms, a type that is not
// pkg/path.Type, ints without a subject, a subject of more than one word,
// and missing or malformed owners.
func (s Settings) Validate() error {
	for i, r := range s.Rules {
		if err := r.validate(); err != nil {
			return fmt.Errorf("rules[%d]: %w", i, err)
		}
	}
	return nil
}

func (r Rule) validate() error {
	switch {
	case r.Type == "" && len(r.Ints) == 0:
		return errors.New("needs type or ints")
	case r.Type != "" && len(r.Ints) > 0:
		return errors.New("has both type and ints; write one rule for each")
	case r.Type != "" && !qualified(r.Type):
		return fmt.Errorf("type %q: want pkg/path.Type", r.Type)
	case r.Type != "" && r.Subject != "":
		return errors.New("subject goes with ints, not type")
	case len(r.Ints) > 0 && len(camel.Words(r.Subject)) != 1:
		return fmt.Errorf("ints need a subject of one name word, such as code; got %q", r.Subject)
	case len(r.Owners) == 0:
		return errors.New("needs owners")
	}
	for _, g := range r.Owners {
		if err := dirglob.Valid(g); err != nil {
			return fmt.Errorf("owners: %w", err)
		}
	}
	return nil
}

func qualified(name string) bool {
	i := strings.LastIndex(name, "/")
	dot := strings.Index(name[i+1:], ".")
	return dot > 0 && !strings.HasSuffix(name, ".")
}

// Parse reads the -rules flag syntax: rules separated by ";", each of
// space-separated type=, ints=, subject= and owners= fields, lists
// comma-separated.
func Parse(v string) ([]Rule, error) {
	var out []Rule
	for _, text := range strings.Split(v, ";") {
		if strings.TrimSpace(text) == "" {
			continue
		}
		var r Rule
		for _, field := range strings.Fields(text) {
			key, val, ok := strings.Cut(field, "=")
			if !ok {
				return nil, fmt.Errorf("rule %q: field %q is not key=value", text, field)
			}
			switch key {
			case "type":
				r.Type = val
			case "subject":
				r.Subject = val
			case "owners":
				r.Owners = strings.Split(val, ",")
			case "ints":
				for _, n := range strings.Split(val, ",") {
					i, err := strconv.ParseInt(n, 0, 64)
					if err != nil {
						return nil, fmt.Errorf("rule %q: ints: %q is not an integer", text, n)
					}
					r.Ints = append(r.Ints, i)
				}
			default:
				return nil, fmt.Errorf("rule %q: unknown field %q (known: type, ints, subject, owners)", text, key)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// rulesFlag is the -rules flag value.
type rulesFlag struct {
	s    *Settings
	text string
}

func (f *rulesFlag) String() string { return f.text }

func (f *rulesFlag) Set(v string) error {
	rules, err := Parse(v)
	if err != nil {
		return err
	}
	f.s.Rules, f.text = rules, v
	return nil
}

// Analyzer reports decisions outside their owners, by the rules of the
// -rules flag; New builds one with explicit settings instead.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns a oneowner Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("oneowner.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "oneowner",
		Doc:  "oneowner: report a decision made outside the package that owns it (opt-in)\n\nEach rule of -rules names a decision (a switch or == on constants of a named type, or on raw integers compared with a named subject) and the owner directories where it may be made; elsewhere it is reported. With no rules nothing is reported.",
		URL:  "https://github.com/chrisrob11/gosloplint#oneowner",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		run(pass, s.Rules)
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(&rulesFlag{s: s}, "rules",
			`rules separated by ";", each "type=pkg/path.Type owners=glob,..." or "ints=N,... subject=word owners=glob,..."`)
	}
	return a
}

func run(pass *analysis.Pass, rules []Rule) {
	pkgPath := modrel.PkgPath(pass)
	dir, ok := modrel.Dir(modrel.ModulePath(pass), pkgPath)
	if !ok {
		return
	}
	var active []Rule
	for _, r := range rules {
		owner := dirglob.Any(r.Owners, dir) ||
			r.Type != "" && r.Type[:strings.LastIndex(r.Type, ".")] == pkgPath
		if !owner {
			active = append(active, r)
		}
	}
	if len(active) == 0 {
		return
	}
	for _, f := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go") || ast.IsGenerated(f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			for _, r := range active {
				switch x := n.(type) {
				case *ast.SwitchStmt:
					checkSwitch(pass, r, x)
				case *ast.BinaryExpr:
					checkCompare(pass, r, x)
				}
			}
			return true
		})
	}
}

func checkSwitch(pass *analysis.Pass, r Rule, sw *ast.SwitchStmt) {
	if sw.Tag == nil {
		return
	}
	for _, cl := range sw.Body.List {
		for _, e := range cl.(*ast.CaseClause).List {
			if what, ok := decides(pass, r, sw.Tag, e); ok {
				pass.Reportf(sw.Pos(), "a switch on %s decides what %s means outside its owner (%s): ask the owner package instead, calling a function there that answers the question (add one if none does)",
					types.ExprString(sw.Tag), what, strings.Join(r.Owners, ", "))
				return
			}
		}
	}
}

func checkCompare(pass *analysis.Pass, r Rule, b *ast.BinaryExpr) {
	if b.Op != token.EQL && b.Op != token.NEQ {
		return
	}
	for _, pair := range [2][2]ast.Expr{{b.X, b.Y}, {b.Y, b.X}} {
		if what, ok := decides(pass, r, pair[0], pair[1]); ok {
			pass.Reportf(b.Pos(), "%s decides what %s means outside its owner (%s): ask the owner package instead, calling a function there that answers the question (add one if none does)",
				types.ExprString(b), what, strings.Join(r.Owners, ", "))
			return
		}
	}
}

// decides reports whether comparing subject with value is r's decision, and
// names what is decided.
func decides(pass *analysis.Pass, r Rule, subject, value ast.Expr) (string, bool) {
	tv := pass.TypesInfo.Types[value]
	if tv.Value == nil {
		return "", false
	}
	if r.Type != "" {
		st := pass.TypesInfo.TypeOf(subject)
		if pass.TypesInfo.Types[subject].Value == nil && isNamed(st, r.Type) {
			return r.Type[strings.LastIndex(r.Type, "/")+1:], true
		}
		return "", false
	}
	if tv.Value.Kind() != constant.Int {
		return "", false
	}
	n, exact := constant.Int64Val(tv.Value)
	if !exact || !slices.Contains(r.Ints, n) {
		return "", false
	}
	name, ok := exprName(subject)
	words := camel.Words(name)
	if !ok || len(words) == 0 || !strings.EqualFold(words[len(words)-1], r.Subject) {
		return "", false
	}
	return strconv.FormatInt(n, 10), true
}

// exprName names e by its last identifier: x, x.y, x.y() and x[i] are
// named y, y, y and x.
func exprName(e ast.Expr) (string, bool) {
	switch v := ast.Unparen(e).(type) {
	case *ast.Ident:
		return v.Name, true
	case *ast.SelectorExpr:
		return v.Sel.Name, true
	case *ast.CallExpr:
		return exprName(v.Fun)
	case *ast.IndexExpr:
		return exprName(v.X)
	}
	return "", false
}

// isNamed reports whether t is the named type name (pkg/path.Type).
func isNamed(t types.Type, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	obj := n.Origin().Obj()
	return obj.Pkg().Path()+"."+obj.Name() == name
}
