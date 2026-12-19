package hedge

import "testing"

func skipIfNoServer(t *testing.T) { t.Skip("no server") }

// From beads: "not yet implemented" says why the test skips, a fact about
// the product, not a hedge.
func TestOpenEmbedded(t *testing.T) {
	// This test requires a running server (embedded mode is not yet implemented;
	// New() always connects over the network).
	skipIfNoServer(t)
}

// From gastown: the table lists the cases that skip, and the skip itself is
// further down.
func TestParseAll(t *testing.T) {
	// Formulas that use features not yet implemented.
	skipped := map[string]string{
		"audit.toml": "uses advice",
	}

	for _, name := range []string{"audit.toml", "build.toml"} {
		t.Run(name, func(t *testing.T) {
			if reason, ok := skipped[name]; ok {
				t.Skip(reason)
			}
			if name == "" {
				t.Error("no name")
			}
		})
	}
}
