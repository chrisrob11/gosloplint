package fixture

import "testing"

func TestParseLong(t *testing.T) {
	got, err := parse("abcdef") // want `test: lines 6-19 duplicate lines 8-21 of a_test.go \(TestParseShort\): make the two one table-driven test, a case per value that differs, or move the shared steps into a helper that calls t.Helper\(\)`
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != 6 {
		t.Errorf("parse = %d, want 6", got)
	}
	again, err := parse("abcdef")
	if err != nil || again != got {
		t.Errorf("parse again = %d, %v, want %d", again, err, got)
	}
	if _, err := parse("abcdef" + "!"); err != nil {
		t.Errorf("parse with a suffix: %v", err)
	}
}
