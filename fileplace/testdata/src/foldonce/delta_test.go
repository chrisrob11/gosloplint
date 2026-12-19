package foldonce_test // want `testname: delta_test.go .*: rename it validation_external_test.go, or name it`

import (
	"testing"

	"foldonce"
)

func TestFour(t *testing.T) { _ = foldonce.Validate("4") }
