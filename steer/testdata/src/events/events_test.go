package events

import "testing"

// A test calling a builder is not the package using its map.
func TestDispatchFailedPayload(t *testing.T) {
	if p := DispatchFailedPayload("a", "b"); p["bead"] != "a" {
		t.Errorf("bead = %v, want a", p["bead"])
	}
}
