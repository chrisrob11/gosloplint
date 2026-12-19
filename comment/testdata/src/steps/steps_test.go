package steps

import "testing"

func checkout(paths []string) int { return len(paths) }

// From multica: each numbered step states a rule the test checks and
// asserts it on its own, so the fix is a subtest per rule, not deleting
// the rules.
func TestSparsePaths(t *testing.T) {
	// 1. Workspace default applies when nothing overrides it. // want `narrates-test: 3 numbered steps in a row \("1. Workspace default applies when nothing overrides it. // want .*", ...\) each state a rule the test checks: make each step a t.Run subtest named for its rule`
	if n := checkout([]string{"packages/workspace-default"}); n != 1 {
		t.Fatal(n)
	}
	// 2. Task-level sparse paths override the workspace default.
	if n := checkout([]string{"services/project", "packages/shared"}); n != 2 {
		t.Fatal(n)
	}
	// 3. Explicit paths override task and workspace defaults.
	if checkout([]string{"apps/web"}) != 1 {
		t.Fatal("explicit")
	}
}

// Steps that read what an earlier one made are one sequence: subtests
// would split what the last step proves.
func TestCumulative(t *testing.T) {
	// 1. Nothing configured. // want `narrates-test: 3 numbered steps in a row \(.*\) build on each other, .. they are one sequence, not subtests: drop the numbers`
	paths := []string{"a"}
	// 2. One path added.
	paths = append(paths, "b")
	// 3. Both count.
	if checkout(paths) != 2 {
		t.Fatal(paths)
	}
}

// From beads: a step that sets the environment is undone when a subtest
// ends, so the steps after it would no longer see it.
func TestPrecedence(t *testing.T) {
	// 1. Nothing set. // want `narrates-test: 3 numbered steps in a row \(.*\) build on each other`
	if checkout(nil) != 0 {
		t.Fatal("unset")
	}
	// 2. The environment sets a port.
	t.Setenv("PORT", "5001")
	if checkout([]string{"env"}) != 1 {
		t.Fatal("env")
	}
	// 3. A flag beats the environment.
	if checkout([]string{"flag"}) != 1 {
		t.Fatal("flag")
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
