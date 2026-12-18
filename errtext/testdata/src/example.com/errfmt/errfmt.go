package errfmt

import "fmt"

// Errorf wraps fmt.Errorf: a call of it with a constant format builds that
// text, as fmt.Errorf's does.
func Errorf(format string, a ...any) error { // want Errorf:"builds errors"
	return fmt.Errorf(format, a...)
}
