package a_test

import (
	"testing"

	"a"
)

// Reported: an external test package wraps the package it tests, which is
// the same module's code.
func mustDoc(t *testing.T) *a.Doc { // want `mustDoc fails the test on the error of Parse`
	d, err := a.Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var _ = mustDoc
