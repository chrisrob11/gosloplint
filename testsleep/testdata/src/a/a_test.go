package a

import (
	"testing"
	tm "time"
)

func TestSleeps(t *testing.T) {
	time := tm.Millisecond
	tm.Sleep(time) // want `time.Sleep in a test`
	t.Run("nested", func(t *testing.T) {
		tm.Sleep(tm.Second) // want `time.Sleep in a test`
	})
}

func TestNotSleeps(t *testing.T) {
	sleep := func(d tm.Duration) {}
	sleep(tm.Second)
	var s sleeper
	s.Sleep(tm.Second)
	deadline := tm.Now().Add(tm.Second)
	for tm.Now().Before(deadline) {
		tm.Sleep(0) // want `time.Sleep in a test`
	}
}

type sleeper struct{}

func (sleeper) Sleep(tm.Duration) {}
