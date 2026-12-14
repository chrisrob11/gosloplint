// Package errs declares Code, so it is always one of Code's owners.
package errs

type Code int

const (
	NotFound Code = iota + 1
	Conflict
	Timeout
)

// Retryable is the decision, made where it belongs.
func (c Code) Retryable() bool {
	switch c {
	case Conflict, Timeout:
		return true
	}
	return c == Timeout
}

type Error struct{ Code Code }

func (e *Error) Error() string { return "errs" }
