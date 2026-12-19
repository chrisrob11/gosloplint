package dialsout

import (
	"context"
	"testing"
	"time"
)

// From clusterbox: the test opens no socket, but Apply with no fake fetcher
// dials out. In a bubble that blocks the clock, and the test hangs, so the
// fake comes first in the message.
func TestApplyContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- Section{}.Apply(ctx) }()
	time.Sleep(50 * time.Millisecond) // want `wait: this time.Sleep lets the goroutine get under way .* and wait on that$`
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("no error")
	}
}
