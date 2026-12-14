package app

import (
	"errors"
	stderr "errors"
	"errs"
	"fmt"
)

var ErrClosed = errors.New("closed") // want `errors.New originates an error outside the packages allowed to \(errs/...\)`

func calls(err error, format string, n int) []error {
	return []error{
		stderr.New("x"),             // want `errors.New originates an error`
		fmt.Errorf("bad %d", n),     // want `fmt.Errorf without %w originates an error outside the packages allowed to \(errs/...\): use their constructors, or wrap a cause with %w`
		fmt.Errorf("load: %w", err), // wraps a cause
		fmt.Errorf(format, n),       // a format that is not constant cannot be read
		errors.Join(err, ErrClosed), // joins errors made elsewhere
		errs.ErrNotFound,            // made in an allowed package
		&errs.Error{Code: 1},        // so is this
	}
}

type parseError struct{ line int } // want `parseError has an Error\(\) string method, so it originates errors outside the packages allowed to \(errs/...\): use their error types`

func (p parseError) Error() string { return "parse" }

type ptrError struct{} // want `ptrError has an Error\(\) string method`

func (*ptrError) Error() string { return "ptr" }

// Not reported: wrappers and decorators of a cause, and Error methods of
// other shapes.

type wrapped struct{ cause error }

func (w wrapped) Error() string { return w.cause.Error() }
func (w wrapped) Unwrap() error { return w.cause }

type multi struct{ causes []error }

func (m *multi) Error() string   { return "multi" }
func (m *multi) Unwrap() []error { return m.causes }

type decorated struct {
	error
	code int
}

type notAnError struct{}

func (notAnError) Error(n int) string { return "" }

type alias = parseError

func local() error {
	type inner struct{}
	return nil
}

var _ = []any{calls, parseError{}, &ptrError{}, wrapped{}, &multi{}, decorated{}, notAnError{}, alias{}, local}
