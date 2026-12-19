package bazel // want `testname: qj7_failopen_test.go names no source file in its directory: .*; BUILD.bazel lists qj7_failopen_test.go: update its file lists in the same edit$`

import "testing"

func TestPutThenGet(t *testing.T) {
	s := Open()
	s.Put("a", 1)
	if s.Get("a") != 1 {
		t.Error("lost")
	}
}
