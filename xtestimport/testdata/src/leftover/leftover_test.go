package leftover_test // want `package leftover_test does not import leftover, the package under test`

import "testing"

func TestNothing(t *testing.T) {
	if 1+1 != 2 {
		t.Fatal("arithmetic")
	}
}
