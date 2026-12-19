package foldonce // want `testname: beta_test.go .*: rename it validation_internal_test.go, or name it`

import "testing"

func TestTwo(t *testing.T) { _ = Validate("2") }
