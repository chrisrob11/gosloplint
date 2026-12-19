package gadget // want `grabbag: helpers_test.go has a grab-bag name`

import "testing"

// helpers_test.go holds a test of build under a grab-bag name.
func TestBuild(t *testing.T) { _ = build() }
