package imported_test

import (
	"os"
	"testing"
)

// TestMain does not import imported, but its package does.
func TestMain(m *testing.M) { os.Exit(m.Run()) }
