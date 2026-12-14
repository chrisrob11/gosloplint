package imported_test

import (
	"testing"

	im "imported"
)

func TestDouble(t *testing.T) {
	if im.Double(2) != 4 {
		t.Fatal("Double(2) != 4")
	}
}
