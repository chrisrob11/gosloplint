package go123

import (
	"testing"
	"time"
)

// testing/synctest came in Go 1.25: a module on 1.23 is not offered it.
func TestWaits(t *testing.T) {
	done := make(chan struct{})
	go func() { close(done) }()
	time.Sleep(time.Second) // want `wait: time.Sleep after starting a goroutine .* call wg.Done and wait on that\. When the state`
	<-done
	time.Sleep(time.Second) // want `time.Sleep waits a fixed time, .* sync.WaitGroup the code signals\. If the sleep shows`
	_ = t.Name()
}
