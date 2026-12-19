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

// ErrBadRequest is every request the runner refuses.
var ErrBadRequest = errors.New("invalid request")

// Check is from artex's runner: one sentinel for all of its refusals, and
// for the text another process sent.
func Check(argv []string, server, reply string) error {
	switch {
	case reply != "":
		return fmt.Errorf("%w: %s", ErrBadRequest, reply)
	case len(argv) == 0:
		return fmt.Errorf("%w: argv must be non-empty", ErrBadRequest)
	case server == "":
		return fmt.Errorf("%w: server %q has no administrator runtime profile", ErrBadRequest, server)
	}
	return nil
}

// Refused tells them from other errors, which returns the sentinel no
// further.
func Refused(err error) bool { return errors.Is(err, ErrBadRequest) || err == ErrInvalidProfileName }
