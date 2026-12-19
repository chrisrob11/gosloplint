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
