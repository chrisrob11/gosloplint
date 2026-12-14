// Package allowedx shares a prefix with app/allowed but is a different
// directory: globs match whole segments.
package allowedx

import "lib"

func f() {
	lib.Clear() // want `lib.Clear may be referenced only from lib/..., app/allowed`
}

var _ = f
