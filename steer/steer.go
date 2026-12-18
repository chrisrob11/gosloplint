// Package steer defines an Analyzer that reports the design shapes generated
// code keeps reaching for, each message saying what to write instead:
//
//   - returns-any: a result of type any or interface{}, or a container of
//     it, when what the function returns shows a better type: one concrete
//     type (a pointer to it when nil is returned too), or its own any
//     parameter unchanged (a type parameter). An interface method returning
//     any is reported by its type alone.
//   - returns-any-shape: such a result built as a map under constant keys,
//     or a slice of such maps: a struct with json tags.
//   - returns-any-pairs: a []any of constant string keys and values, slog's
//     arguments: []slog.Attr.
//   - returns-interface: an unexported interface with one implementation,
//     none in its test files, whose methods return another interface.
//   - returns-one-concrete: an interface result where every return statement
//     returns the same concrete type, so the interface hides nothing.
//   - sole-implementation: a New* function returning an interface its own
//     package declares and only one of its package-level types implements.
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
//
// The forwarder checks skip test files, a function or callee used as a
// value outside test files, a method of the name and signature of a method
// of a named interface the package can see (only the name and arity, for a
// generic interface's), linkname, noinline and Deprecated: functions, and a
// callee that is recursive, bodiless, or built per platform.
//
// The return checks leave alone what is idiomatic Go: values the function
// did not build (a parameter, a field, a call's result, decoded JSON), a
// factory of two or more concrete types, a slice or map of an interface
// (a []*T does not convert to the []I a caller needs), error and the
// interfaces that embed it, the standard library's interfaces unless one
// type hides behind them, an exported function hiding an unexported type
// behind an interface with other implementations, a func type adapting a
// func to an interface (http.HandlerFunc), a function declared again for
// another platform, and a signature something else fixes: a method an
// interface names (this package's or one it can see, or MarshalYAML), a
// function or literal used as a value, a func-typed field, parameter or
// type.
//
// Every check reads one package, through its type information. An
// implementation of an interface declared in another package, or in a
// package importing this one, is not seen; sole-implementation counts the
// package's own non-test types, and those the build constraints leave out
// by their methods' names. Generated files are skipped.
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
		Doc:  "steer: report results typed any or an interface that hide a better type, typed nils, interfaces with one implementation, unbounded recursion, and second names for one function\n\nChecks: returns-any, returns-any-shape, returns-any-pairs, returns-interface, returns-one-concrete, sole-implementation, typed-nil, unguarded-recursion (only in -recursion-packages), twin-wrapper, alias. -disable turns checks off; disabling returns-any disables its cases too.",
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
			"comma-separated checks not to run: returns-any (with returns-any-shape and returns-any-pairs), returns-interface, returns-one-concrete, sole-implementation, typed-nil, unguarded-recursion, twin-wrapper, alias")
		a.Flags.Var(listflag.List{Items: &s.RecursionPackages}, "recursion-packages",
			`comma-separated import path patterns whose recursion unguarded-recursion reads ("..." matches anything)`)
	}
	return a
}
