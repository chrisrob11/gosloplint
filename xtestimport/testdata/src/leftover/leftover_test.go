package leftover_test // want `package leftover_test does not import leftover, the package under test, so nothing ties it to the package it sits beside: declare its files package leftover \(a test that reads the source tree or generated files works the same there\), or import leftover if the tests are meant to use it`

import "testing"

func TestNothing(t *testing.T) {
	if 1+1 != 2 {
		t.Fatal("arithmetic")
	}
}
