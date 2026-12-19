package a

import (
	"sync"
	"testing"
	"time"
)

type hub struct {
	mu  sync.Mutex
	ids []int
}

func (h *hub) publish(n int) {
	for i := range n {
		h.mu.Lock()
		h.ids = append(h.ids, i)
		h.mu.Unlock()
	}
}

func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.ids)
}

// The sleep lets the publishing overlap the count, and wg.Wait comes later:
// a wait for the goroutine here would end the race under test. From tuios'
// TestEventHubResumeNoDuplicatesUnderLoad.
func TestResumeUnderLoad(t *testing.T) {
	h := &hub{}
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() {
		<-start
		h.publish(500)
	})
	close(start)
	time.Sleep(time.Millisecond) // want `wait: this time.Sleep lets the goroutine get under way before the next step, .* do not wait for the goroutine's end here, .* Have it close a channel`
	before := h.count()
	wg.Wait()
	if h.count() < before {
		t.Fatal("lost some")
	}
}

// A wait for the goroutine where the sleep is would hang: stop ends it.
func TestServeUntilStopped(t *testing.T) {
	stop, done := make(chan struct{}), make(chan int)
	go func() {
		<-stop
		done <- 1
	}()
	time.Sleep(20 * time.Millisecond) // want `wait: this time.Sleep lets the goroutine get under way before the next step`
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("still serving")
	}
}

// Nothing runs between the sleep and the wait: the wait alone does.
func TestPublishes(t *testing.T) {
	h := &hub{}
	done := make(chan struct{})
	go func() {
		h.publish(5)
		close(done)
	}()
	time.Sleep(20 * time.Millisecond) // want `wait: time.Sleep after starting a goroutine waits a fixed time for it, not for its result`
	<-done
	if h.count() != 5 {
		t.Fatal("lost some")
	}
}

func executeWithTimeout(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("timed out")
	}
}

// The loop has the deadline of the function that runs it. Not reported. From
// etcd's member_no_proxy_test.go.
func TestLoopGivenATimeout(t *testing.T) {
	h := &hub{}
	executeWithTimeout(t, 10*time.Second, func() {
		for {
			if h.count() == 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
	})
}
