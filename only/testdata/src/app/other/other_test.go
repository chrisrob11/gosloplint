package other

import (
	"testing"

	"lib"
)

// A test file is checked like any other file.
func TestClear(t *testing.T) {
	lib.Clear() // want `lib.Clear may be referenced only from`
}
