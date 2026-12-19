package suite

import "testing"

// cmux_test.go names what it exercises: no source file of a suite is its
// subject.
func TestConnectionMultiplexing(t *testing.T) { _ = startCluster() }
