package tiny

import "testing"

func TestSanitizeDBName(t *testing.T) {
	if sanitizeDBName("a") != "a" {
		t.Fatal("changed")
	}
}
