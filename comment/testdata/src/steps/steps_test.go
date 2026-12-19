package steps

import "testing"

func checkout(paths []string) int { return len(paths) }

// From multica: each numbered step states a rule the test checks and
// asserts it on its own, so the fix is a subtest per rule, not deleting
// the rules.
func TestSparsePaths(t *testing.T) {
	// 1. Workspace default applies when nothing overrides it. // want `narrates-test: 3 numbered steps in a row \("1. Workspace default applies when nothing overrides it. // want .*", ...\) each state a rule the test checks: make them a table of t.Run subtests, or one t.Run each, named for the rule, so a failure names the rule that broke, and drop the numbers; keep in one subtest two steps the second of which needs what the first did`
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
	// 1. Nothing configured. // want `narrates-test: 3 numbered steps in a row \(.*\) are one sequence, not subtests, as the one at line 32 checks nothing on its own: drop the numbers, and where the order matters say why in place of a number`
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
	// 1. Nothing set. // want `narrates-test: 3 numbered steps in a row \(.*\) are one sequence, not subtests, as the one at line \d+ calls t.Setenv, which a subtest's end would undo`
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

type draft struct{ parts []string }

func apply(d *draft, part string) error { d.parts = append(d.parts, part); return nil }

func valid(d *draft) bool { return len(d.parts) < 9 }

// From larkcli: every step changes the one draft, made before the first, so
// the last proves nothing in a subtest of its own.
func TestPatches(t *testing.T) {
	d := &draft{}
	// Step 1: add the inline part. // want `narrates-test: 3 numbered steps in a row \(.*\) are one sequence, not subtests, as the one at line \d+ uses d, which an earlier one may have changed`
	if err := apply(d, "inline"); err != nil {
		t.Fatal(err)
	}
	// Step 2: set the body, which restructures the tree.
	if err := apply(d, "body"); err != nil {
		t.Fatal(err)
	}
	// Step 3: drop the reference, so the orphan goes.
	if err := apply(d, "none"); err != nil || len(d.parts) != 3 {
		t.Fatal(err, d.parts)
	}
}

// Steps that only read what was made before them are rules still.
func TestReads(t *testing.T) {
	d := &draft{parts: []string{"a"}}
	// 1. One part is valid. // want `narrates-test: 3 numbered steps in a row \(.*\) each state a rule the test checks`
	if !valid(d) {
		t.Fatal("one")
	}
	// 2. It holds one part.
	if len(d.parts) != 1 {
		t.Fatal("count")
	}
	// 3. The part is the first.
	if d.parts[0] != "a" {
		t.Fatal("first")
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
