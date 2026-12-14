package lib_test

import (
	"testing"

	"lib"
)

// Not reported: an external test package lives in the declaring directory.
func TestRaw(t *testing.T) {
	lib.Clear()
	(&lib.Store{}).Raw()
}
