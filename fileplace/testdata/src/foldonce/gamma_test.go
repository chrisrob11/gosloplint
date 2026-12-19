package foldonce // want `testname: gamma_test.go .*: its tests use validation.go alone: name it for the behaviour`

import "testing"

func TestThree(t *testing.T) { _ = Validate("3") }
