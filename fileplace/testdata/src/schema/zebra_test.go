package schema // want `testname: zebra_test.go names no source file in its directory: its tests use controls.go alone: rename it controls_test.go, or name it for the behaviour`

import "testing"

func TestShortens(t *testing.T) { _ = Cut("ab", 1) }
