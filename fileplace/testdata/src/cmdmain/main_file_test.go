package main // want `testname: main_file_test.go names no source file`

import "testing"

func TestRunLimitC(t *testing.T) { _ = runLimit }
