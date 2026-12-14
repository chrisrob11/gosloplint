// Package errorigin defines an Analyzer that reports an error originated
// outside the packages allowed to originate errors. It is opt-in: with no
// -allow globs it reports nothing.
//
// A codebase that gives its errors structure (a code, a retry class, a
// status) does it in a few packages: the error package and its
// constructors. An error made anywhere else with errors.New or fmt.Errorf
// has none of that structure, and reaches the client as an unclassified
// failure.
//
// Reported, in non-test, non-generated files of packages whose
// module-relative directory matches none of the -allow globs (whole
// segments, /... for a subtree):
//   - a call of errors.New;
//   - a call of fmt.Errorf whose format is a constant with no %w verb;
//   - a type declared at package level that declares an Error() string
//     method itself (on the value or the pointer), and has no Unwrap
//     method: a new kind of error.
//
// A package-level error variable is reported through its initialiser
// (var ErrX = errors.New(...)), so it is not reported a second time.
//
// Not reported: returning, wrapping or joining an error made elsewhere
// (errors.Join, errors.Is, As, Unwrap); fmt.Errorf with %w, which adds
// context to a cause; fmt.Errorf with a format that is not constant, which
// cannot be read; a type with an Unwrap method, which wraps a cause rather
// than originating one; a type whose Error method is promoted from an
// embedded field, which decorates a cause; and tests, which make errors to drive the code.
package errorigin

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/dirglob"
	"github.com/chrisrob11/gosloplint/internal/listflag"
	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// Settings configures an Analyzer built by New.
type Settings struct {
	// Allow are the module-relative directory globs where errors may
	// originate. Empty turns the analyzer off.
	Allow []string
}

// Validate reports a malformed glob.
func (s Settings) Validate() error {
	for _, g := range s.Allow {
		if err := dirglob.Valid(g); err != nil {
			return err
		}
	}
	return nil
}

// Analyzer reports errors originated outside the -allow globs; New builds
// one with explicit settings instead.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns an errorigin Analyzer configured by s rather than by flags.
// It panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("errorigin.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "errorigin",
		Doc:  "errorigin: report an error originated outside the packages allowed to (opt-in)\n\nOutside the -allow directory globs, reports errors.New, fmt.Errorf without %w, and a type with an Error() string method and no Unwrap. With no -allow nothing is reported.",
		URL:  "https://github.com/chrisrob11/gosloplint#errorigin",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		if len(s.Allow) == 0 {
			return nil, nil
		}
		run(pass, s.Allow)
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(listflag.List{Items: &s.Allow}, "allow",
			"comma-separated module-relative directory globs where errors may originate; empty turns errorigin off")
	}
	return a
}

func run(pass *analysis.Pass, allow []string) {
	dir, ok := modrel.Dir(modrel.ModulePath(pass), modrel.PkgPath(pass))
	if !ok || dirglob.Any(allow, dir) {
		return
	}
	where := strings.Join(allow, ", ")
	for _, f := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go") || ast.IsGenerated(f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				checkCall(pass, x, where)
			case *ast.TypeSpec:
				checkType(pass, x, where)
			}
			return true
		})
	}
}

func checkCall(pass *analysis.Pass, call *ast.CallExpr, where string) {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return
	}
	switch path, name := fn.Pkg().Path(), fn.Name(); {
	case path == "errors" && name == "New":
		pass.Reportf(call.Pos(), "errors.New originates an error outside the packages allowed to (%s): use their constructors", where)
	case path == "fmt" && name == "Errorf" && len(call.Args) > 0:
		v := pass.TypesInfo.Types[call.Args[0]].Value
		if v != nil && v.Kind() == constant.String && !strings.Contains(constant.StringVal(v), "%w") {
			pass.Reportf(call.Pos(), "fmt.Errorf without %%w originates an error outside the packages allowed to (%s): use their constructors, or wrap a cause with %%w", where)
		}
	}
}

func checkType(pass *analysis.Pass, ts *ast.TypeSpec, where string) {
	tn, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
	if !ok || tn.IsAlias() || tn.Parent() != pass.Pkg.Scope() {
		return
	}
	named, ok := tn.Type().(*types.Named)
	if !ok || !declaresError(named) || hasUnwrap(types.NewPointer(named)) {
		return
	}
	pass.Reportf(ts.Name.Pos(), "%s has an Error() string method, so it originates errors outside the packages allowed to (%s): use their error types",
		ts.Name.Name, where)
}

// declaresError reports whether t declares Error() string itself, not
// through an embedded field: a struct embedding an error decorates a cause.
func declaresError(t *types.Named) bool {
	for m := range t.Methods() {
		if m.Name() == "Error" && isErrorSig(m.Signature()) {
			return true
		}
	}
	return false
}

// hasUnwrap reports whether t's method set has Unwrap() error or Unwrap()
// []error. A pointer's method set includes its element's.
func hasUnwrap(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "Unwrap")
	fn, ok := obj.(*types.Func)
	return ok && isUnwrapSig(fn.Signature())
}

func isErrorSig(s *types.Signature) bool {
	return s.Params().Len() == 0 && s.Results().Len() == 1 &&
		types.Identical(s.Results().At(0).Type(), types.Typ[types.String])
}

func isUnwrapSig(s *types.Signature) bool {
	if s.Params().Len() != 0 || s.Results().Len() != 1 {
		return false
	}
	errType := types.Universe.Lookup("error").Type()
	r := s.Results().At(0).Type()
	return types.Identical(r, errType) || types.Identical(r, types.NewSlice(errType))
}
