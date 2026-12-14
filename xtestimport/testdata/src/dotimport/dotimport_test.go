package dotimport_test

import (
	"testing"

	. "dotimport"
)

func TestDouble(t *testing.T) {
	if Double(2) != 4 {
		t.Fatal("Double(2) != 4")
	}
}
