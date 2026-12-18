package tests

import "testing"

// TestA guards the bug where A returned zero; regression for #123.
func TestA(t *testing.T) {
	if A() != 1 {
		t.Fatal("A")
	}
}

// TestB now uses a table. // want `history: "now uses"`
func TestB(t *testing.T) {
	if A() != 1 {
		t.Fatal("A")
	}
}

// BenchmarkClean compares compiling each pattern per line with compiling
// it once: "the old approach" names the baseline it measures against.
func BenchmarkClean(b *testing.B) {
	for b.Loop() {
		// Old approach: compile for each line
		_ = A()
		// New approach: compile once
		_ = A()
	}
}

// TestC keeps the old implementation around. // want `history: "old implementation"`
func TestC(t *testing.T) {}
