package foldtest // want `testname: reels_test.go names no source file in its directory: its tests use tape.go alone: fold them into tape_test.go, or name it for the behaviour`

import "testing"

func TestLength(t *testing.T) { t.Log(Tape()) }
