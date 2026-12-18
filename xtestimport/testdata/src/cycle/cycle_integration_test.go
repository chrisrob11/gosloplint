package cycle_test

import (
	"testing"

	"cycle/site"
)

// The test reaches cycle through site, which imports cycle: in package
// cycle, importing site would be an import cycle, so it stays external.
func TestBuild(t *testing.T) {
	if site.Build("en").Name != "en" {
		t.Fatal("wrong language")
	}
}
