// Package codes is below errs, which errs/... allows.
package codes

import "fmt"

func Bad(n int) error { return fmt.Errorf("bad %d", n) }
