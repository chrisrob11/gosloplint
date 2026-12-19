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
	time.Sleep(50 * time.Millisecond) // want `wait: time.Sleep after starting a goroutine .* and wait on that, or, after giving the code under test a fake for every network, process and file-watch dependency \(this package uses \*http.Client.Do, and a goroutine blocked on real I/O stops the bubble's clock, so the test hangs\), run the test inside synctest.Test`
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("no error")
	}
}
