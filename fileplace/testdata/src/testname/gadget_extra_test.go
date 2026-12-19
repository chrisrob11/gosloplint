package gadget // want `testname: gadget_extra_test.go names no source file`

import "testing"

func TestBuildTwice(t *testing.T) { _ = build }
