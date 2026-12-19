package bag // want `grabbag: helpers_test.go has a grab-bag name`

import "testing"

// helpers_test.go holds a test of server under a grab-bag name: it belongs
// in server's test file.
func TestServer(t *testing.T) { _ = server(1) }
