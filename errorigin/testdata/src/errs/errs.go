// Package errs is allowed to originate errors.
package errs

import "errors"

var ErrNotFound = errors.New("not found")

type Error struct{ Code int }

func (e *Error) Error() string { return "errs" }
