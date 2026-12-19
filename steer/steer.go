// Package steer defines an Analyzer that reports the design shapes generated
// code keeps reaching for, each message saying what to write instead:
//
//   - returns-any: a result of type any or interface{}, or a container of
//     it, when what the function returns shows a better type: one concrete
//     type, or its own any parameter unchanged (a type parameter); nil only
//     beside false: the value type. An interface method's, by what the
//     package's implementations return: one type, or one each (generic).
//   - returns-any-nil: such a result that is nil or one concrete type: *T,
//     nil for none, or the pointer parameter it dereferences. Not when some
//     call's result lands as one value in an any (a parameter, field,
//     variable or result, or a side of == against one), where a nil *T
//     would not be nil.
//   - returns-any-shape: such a result built as a map under constant keys,
//     or a slice of such maps, outside test files: a struct with json tags,
//     or a Kubernetes kind's typed struct. Not when a call hands it to a
//     slot of its own map type, when code asserts it back to a map, or when
//     a return hands back a map whose keys cannot be read.
//   - returns-any-pairs: a []any of constant string keys and values, slog's
//     arguments: []slog.Attr.
//   - returns-interface: an unexported interface with one implementation,
//     whose methods return another interface, and which no code asserts to.
//   - returns-one-concrete: an interface result, not the standard
//     library's, where every return statement returns the same concrete
//     type, and none returns nil for none.
//   - sole-implementation: a New* function returning an interface its own
//     package declares and only one of its package-level types implements,
//     unless the package's API takes it, or, importable, returns or holds
//     it elsewhere.
//   - typed-nil: a local variable declared with no value (var e *MyErr)
//     returned as an interface on a path that may leave it nil.
//   - unguarded-recursion: a self- or mutually recursive group of functions
//     in which no function names a depth. Off unless RecursionPackages (the
//     -recursion-packages flag) names the package.
//   - twin-wrapper: an exported function or method whose whole body calls
//     the unexported one of its name with the first letter lowercased (Fail
//     and fail), of the same receiver and signature, passing its parameters
//     through unchanged and in order.
//   - alias: any other such forwarder: a function calling another of the
//     package's functions, or a method another method of its receiver, of
//     an identical signature, with its parameters unchanged and in order.
//     An exported one calling an unexported one is fixed by a rename,
//     unless the unexported one has more than two other callers.
//
// The forwarder checks skip test files, func init, functions used as
// values, interface methods, linkname, noinline and Deprecated:
// functions, callees that are recursive, bodiless or built per platform,
// and a member of a family named in parallel whose sibling adapts its
// arguments.
//
// The return checks leave alone what is idiomatic Go: values the function
// did not build, a factory of two or more concrete types, a slice or map
// of an interface, error, the standard library's interfaces unless one
// type hides behind them, a nil for none, and a signature something else
// fixes (an interface's method, a callback, a func-typed field).
//
// Every check reads one package, through its type information; to count
// an interface's implementations steer also reads the package's test files
// and, for an exported interface, its module's other packages, from
// source. docs/analyzers/steer.md lists every rule. Generated files are
// skipped.
package steer

import (
	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// Analyzer reports the steer shapes. Its settings come from the -disable and
// -recursion-packages flags; New builds one with explicit settings instead.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns a steer Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("steer.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlags bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "steer",
		Doc:  "steer: report results typed any or an interface that hide a better type, typed nils, interfaces with one implementation, unbounded recursion, and second names for one function\n\nChecks: returns-any, returns-any-nil, returns-any-shape, returns-any-pairs, returns-interface, returns-one-concrete, sole-implementation, typed-nil, unguarded-recursion (only in -recursion-packages), twin-wrapper, alias. -disable turns checks off; disabling returns-any disables its cases too.",
		URL:  "https://github.com/chrisrob11/gosloplint#steer",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		newChecker(pass, *s).run()
		return nil, nil
	}
	if withFlags {
		a.Flags.Var(listflag.List{Items: &s.Disable}, "disable",
			"comma-separated checks not to run: returns-any (with returns-any-nil, returns-any-shape and returns-any-pairs), returns-interface, returns-one-concrete, sole-implementation, typed-nil, unguarded-recursion, twin-wrapper, alias")
		a.Flags.Var(listflag.List{Items: &s.RecursionPackages}, "recursion-packages",
			`comma-separated import path patterns whose recursion unguarded-recursion reads ("..." matches anything)`)
	}
	return a
}
