package slop_test

import (
	"strings"
	"testing"
)

// TestUpper no longer imports slop: a leftover from a refactor.
func TestUpper(t *testing.T) {
	if got := strings.ToUpper("a"); got != "A" {
		t.Fatalf("ToUpper(a) = %q, want A", got)
	}
}
