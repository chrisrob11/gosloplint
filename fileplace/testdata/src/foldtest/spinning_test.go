package foldtest // want `testname: spinning_test.go names no source file in its directory: its tests use disk.go alone: rename it disk_internal_test.go, or name it for the behaviour`

import "testing"

// disk_test.go is of another package: folded into it, these would not
// compile.
func TestSize(t *testing.T) { t.Log(Disk()) }
