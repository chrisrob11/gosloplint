package fixture

import "testing"

func TestNullText(t *testing.T) {
	if s, ok := nullText("a").(string); !ok || s != "a" {
		t.Errorf("nullText = %q, %v", s, ok)
	}
}
