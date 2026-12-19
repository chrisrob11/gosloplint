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
	time.Sleep(50 * time.Millisecond) // want `wait: time.Sleep after starting a goroutine .* and wait on that\. When it waits for a state`
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("no error")
	}
}
