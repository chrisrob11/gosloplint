package main // want `testname: main_debug_test.go names no source file`

import "testing"

func TestRunLimitA(t *testing.T) { _ = runLimit }
