package a

import (
	"runtime"
	"testing"
)

// The unix table has one case, but it is the windows table's sibling, split
// by platform: a case added to it is a row, so it is not reported.
func TestPlatformTables(t *testing.T) {
	windowsCases := []tc{{1, 2}, {3, 4}}
	unixCases := []tc{{5, 6}}
	if runtime.GOOS == "windows" {
		for _, c := range windowsCases {
			_ = c
		}
	} else {
		for _, c := range unixCases {
			_ = c
		}
	}
}

// An if on anything but the platform is no such split.
func TestFlagTables(t *testing.T) {
	short := testing.Short()
	if short {
		for _, c := range []tc{{1, 2}, {3, 4}} {
			_ = c
		}
	} else {
		for _, c := range []tc{{5, 6}} { // want `this loop ranges over a table of one case`
			_ = c
		}
	}
}

// Nor is a sibling table of one case too.
func TestBothPlatformTablesOfOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		for _, c := range []tc{{1, 2}} { // want `this loop ranges over a table of one case`
			_ = c
		}
	} else {
		for _, c := range []tc{{5, 6}} { // want `this loop ranges over a table of one case`
			_ = c
		}
	}
}
