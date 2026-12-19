package a

import (
	"testing"
	"testing/synctest"
	"time"
)

// Not reported: inside a synctest bubble, time.Sleep advances the fake
// clock: it is instant and deterministic.
func TestTimeoutInABubble(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		go func() { time.Sleep(time.Minute) }()
		time.Sleep(time.Hour)
		synctest.Wait()
	})
}

// Not reported: a table's funcs run inside the bubble the test starts.
func TestTableInABubble(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func()
	}{
		{"idle", func() { time.Sleep(7 * time.Minute) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { tc.run() })
		})
	}
}

// Not reported: a helper that calls synctest.Wait only works in a bubble.
func advance(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// Not reported: helpers and methods in a file of bubble tests are called
// from the bubbles.
type clock struct{}

func (clock) suspend(d time.Duration) { time.Sleep(d) }

func idle(d time.Duration) { time.Sleep(d) }

// Reported: a test in the same file that starts no bubble.
func TestOutsideTheBubble(t *testing.T) {
	time.Sleep(50 * time.Millisecond) // want `time.Sleep is the last statement of the test`
}

var _ = []any{advance, clock{}.suspend, idle}
