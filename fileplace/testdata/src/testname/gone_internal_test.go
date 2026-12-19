package gadget // want `testname: gone_internal_test.go names no source file`

import "testing"

func TestBuildOnce(t *testing.T) { _ = build }
