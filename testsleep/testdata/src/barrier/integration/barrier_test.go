// Package integration tests run against a real cluster, which no fake clock
// reaches: synctest is not offered.
package integration

import (
	"testing"
	"time"
)

func TestDoubleBarrier(t *testing.T) {
	donec := make(chan struct{})
	defer close(donec)
	time.Sleep(50 * time.Millisecond) // want `window: .* send a later event through the same path, wait for that one with a deadline, then check; with no later event to send, wait on a hook or a count of tries that shows the code got that far, then check; when it must come down`
	select {
	case donec <- struct{}{}:
		t.Fatal("barrier did not enter-wait")
	default:
	}
}
