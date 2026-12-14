// Package sub is below errs, which errs/... owns.
package sub

import "errs"

func retry(c errs.Code) bool { return c == errs.Timeout }

var _ = retry
