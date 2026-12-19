package foldtest // want `testname: both_test.go names no source file in its directory: its tests use disk.go, tape.go: move each test to the test file of the source it is about \(disk_test.go\), or name it`

import "testing"

func TestSum(t *testing.T) { t.Log(Tape(), Disk()) }
