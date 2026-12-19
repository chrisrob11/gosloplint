package gadget_test // want `testname: extra_coverage_test.go names no source file`

import (
	"testing"

	"testname"
)

func TestNewerTwice(t *testing.T) { _ = gadget.Newer }
