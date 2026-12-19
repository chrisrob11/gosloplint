package bodyfix

import "testing"

type wire struct{ sent int }

func apply(*wire) error { return nil }

// From beads: a comment opening a subtest says again what its name says.
func TestApply(t *testing.T) {
	t.Run("a spawner flag on any other edge is a no-op, and is not refused", func(t *testing.T) {
		// The snapshot advertises no capability at all: the flag is gated // want `body-why: comment in a function body is 4 lines, limit 3: it opens a subtest, whose name already says what it checks: cut what the name says, keep the why in a line or two, or move it into the name, or exempt`
		// only where the role reads it, so a blocks edge carrying it dials
		// an older server rather than refusing, and drops the flag instead
		// of sending a member that server would answer with a 400.
		w := &wire{}
		if err := apply(w); err != nil {
			t.Fatal(err)
		}
	})
}

// From substrate: in a test, the lines a long comment explains go to a
// helper or a subtest, not to a function of the package.
func TestUpgrade(t *testing.T) {
	w := &wire{}
	// Every actor resumes on a new worker with its memory, or cold-boots // want `body: comment in a function body is 4 lines, limit 3: a long explanation above several statements says the code wants a name; move the lines it explains into a helper, or a t.Run subtest, whose name carries it, and cut what narrates the next lines, or exempt`
	// on the new default runtime when its version was retired, and so does
	// one created after the upgrade from the old golden snapshot, which
	// is why the fresh actor joins the list here.
	w.sent++
	if err := apply(w); err != nil {
		t.Fatal(err)
	}
}
