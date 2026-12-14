package other

import "errs"

// Not reported: a test asserts on a value rather than deciding with it.
func check(c errs.Code) bool { return c == errs.NotFound }

var _ = check
