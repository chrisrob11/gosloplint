package profiles

import (
	"errors"
	"fmt"
	"io"
)

// ErrInvalidProfileName is what a bad profile name matches.
var ErrInvalidProfileName = errors.New("invalid profile name")

type taggedError struct {
	msg      string
	sentinel error
}

func (e *taggedError) Error() string        { return e.msg }
func (e *taggedError) Is(target error) bool { return target == e.sentinel }

func tagged(sentinel error, msg string) error { return &taggedError{msg: msg, sentinel: sentinel} }

// Validate is from pinchtab: the visible text stays, the sentinel matches.
func Validate(name string) error {
	if name == ".." {
		return tagged(ErrInvalidProfileName, "profile name cannot contain '..'")
	}
	return nil
}

// DirtyError and Merge both build "the main checkout", from tuios: only
// the first is found by errors.As.
type DirtyError struct{ Count int }

func (e *DirtyError) Error() string {
	return fmt.Sprintf("the main checkout has %d uncommitted changes", e.Count)
}

func Merge(on string) error { return fmt.Errorf("the main checkout is on %s", on) }

// Read wraps another package's sentinel, and Describe wraps none: neither
// text is carried by an error of this package.
func Read() error { return fmt.Errorf("profile store ended too early: %w", io.EOF) }

func Describe() error {
	return fmt.Errorf("profile label is not usable here: %v", ErrInvalidProfileName)
}
