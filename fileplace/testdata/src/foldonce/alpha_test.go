package foldonce // want `testname: alpha_test.go .*: rename it validation_test.go, or name it`

import "testing"

func TestOne(t *testing.T) { _ = Validate("1") }
