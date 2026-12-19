package steps

import "testing"

func checkout(paths []string) int { return len(paths) }

// From multica: each numbered step states a rule the test checks, so the
// fix is a subtest per rule, not deleting the rules.
func TestSparsePaths(t *testing.T) {
	// 1. Workspace default applies when nothing overrides it. // want `narrates-test: 3 numbered steps in a row \("1. Workspace default applies when nothing overrides it. // want .*", ...\) each state a rule the test checks: make each step a t.Run subtest named for its rule`
	n := checkout([]string{"packages/workspace-default"})
	// 2. Task-level sparse paths override the workspace default.
	n += checkout([]string{"services/project", "packages/shared"})
	// 3. Explicit paths override task and workspace defaults.
	if checkout([]string{"apps/web"}) != 1 || n != 3 {
		t.Fatal(n)
	}
}

// Unnumbered narration in a test is narration still.
func TestNarrated(t *testing.T) {
	// Create the paths // want `narrates: 3 comments in a row narrate each step`
	paths := []string{"a"}
	// Compute the count
	n := checkout(paths)
	// Check the count
	if n != 1 {
		t.Fatal(n)
	}
}
