package bag

import "testing"

// common_test.go holds fixtures the package's tests share and no test of
// its own: no one test file is a better home for them.
type fakeClock struct{ now int }

func newFakeClock(t *testing.T) *fakeClock {
	t.Helper()
	return &fakeClock{}
}
