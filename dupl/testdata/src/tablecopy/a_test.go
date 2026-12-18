package fixture

import "testing"

// TestParseShort and TestParseLong are one test with the input changed: a
// table of two cases is the fix, not a function.
func TestParseShort(t *testing.T) {
	got, err := parse("ab")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != 2 {
		t.Errorf("parse = %d, want 2", got)
	}
	again, err := parse("ab")
	if err != nil || again != got {
		t.Errorf("parse again = %d, %v, want %d", again, err, got)
	}
	if _, err := parse("ab" + "!"); err != nil {
		t.Errorf("parse with a suffix: %v", err)
	}
}
