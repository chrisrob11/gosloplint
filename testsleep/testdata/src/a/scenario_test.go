package a

import (
	"context"
	"sync"
	"testing"
	"time"
)

type session struct{ at time.Time }

func writeSession() session { return session{time.Now()} }

// From open-code-review: sessions sort by a timestamp of one-second
// resolution, so the sleep only lets that clock tick.
func TestSessionsSortNewestFirst(t *testing.T) {
	older := writeSession()
	time.Sleep(1100 * time.Millisecond) // want `timestamp: a time.Sleep of just over a second only lets a clock of one-second resolution`
	newer := writeSession()
	if !newer.at.After(older.at) {
		t.Fatal("not newer")
	}
}

type dedup struct{ seen map[string]time.Time }

func (d *dedup) isDuplicate(id string) bool { return false }

// From larkcli: the writers are joined before the sleep, which lets the
// 5ms TTL run out, not the goroutines finish.
func TestEvictionAfterTTL(t *testing.T) {
	d := &dedup{}
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.isDuplicate("evt")
		}()
	}
	wg.Wait()
	time.Sleep(10 * time.Millisecond) // want `timestamp: a time.Sleep of a few milliseconds`
	if d.isDuplicate("evt") {
		t.Error("evicted ID reported as duplicate")
	}
}

// From beads: the sleep outlasts a TTL a database judges.
func TestLeasesExpire(t *testing.T) {
	const ttl = time.Second
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done() }()
	wg.Wait()
	time.Sleep(ttl + 1500*time.Millisecond) // want `fake-latency: the delay is the scenario \(a deadline or a TTL to run out\), .* make the duration a setting the test sets to milliseconds, or give the code a now func the test moves, or, when only Go's clock judges it, run the test inside synctest.Test`
	writeSession()
}

func snapshot(ctx context.Context) error { return ctx.Err() }

// From etcd: the goroutine is joined, and the sleep burns the deadline set
// before it.
func TestSnapshotTimesOut(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		cancel()
		close(done)
	}()
	<-done
	ctx, cancel = context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	time.Sleep(700 * time.Millisecond) // want `fake-latency: the delay is the scenario`
	if snapshot(ctx) == nil {
		t.Error("no timeout")
	}
}

type unaryHandler func(ctx context.Context, req any) (any, error)

func intercept(ctx context.Context, h unaryHandler) (any, error) { return h(ctx, nil) }

// From substrate: the delay is in a fake handler the interceptor times.
func TestElapsedTrailer(t *testing.T) {
	handler := func(ctx context.Context, req any) (any, error) {
		time.Sleep(5 * time.Millisecond) // want `fake-latency: time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: .* block on ctx.Done\(\) or a channel the test closes`
		return "response", nil
	}
	if _, err := intercept(context.Background(), handler); err != nil {
		t.Fatal(err)
	}
}

type spinner struct{}

func (s *spinner) Start() {}
func (s *spinner) Stop()  {}

// From gh-aw: a smoke test that Start and Stop run.
func TestSpinnerStartsAndStops(t *testing.T) {
	s := &spinner{}
	s.Start()
	time.Sleep(10 * time.Millisecond) // want `wait: time.Sleep between Start and Stop only gives the background work a moment to run`
	s.Stop()
}

// From larkcli: the timeout bounds the whole test; the sleep waits for the
// hub to see the connection go, so polling for that is the fix.
func TestHubSeesDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	time.Sleep(100 * time.Millisecond) // want `time.Sleep waits a fixed time, not for the condition`
	if snapshot(ctx) != nil {
		t.Error("expired")
	}
}

// From beads: the comment says which clock must tick.
func TestClaimKeepsStart(t *testing.T) {
	first := writeSession()
	time.Sleep(1100 * time.Millisecond) // DATETIME is second-granular // want `timestamp: a time.Sleep of just over a second`
	if writeSession() == first {
		t.Fatal("same start")
	}
}

// From magpie: a second, but for a port to be let go, not for a clock.
func TestPortIsLetGo(t *testing.T) {
	writeSession()
	time.Sleep(1200 * time.Millisecond) // want `time.Sleep waits a fixed time, not for the condition`
	writeSession()
}

// From prometheus: the timer measures the sleep, so it is no smoke test.
func TestTimerMeasures(t *testing.T) {
	s := &spinner{}
	s.Start()
	time.Sleep(20 * time.Millisecond) // want `time.Sleep waits a fixed time, not for the condition`
	s.Stop()
	if *s != (spinner{}) {
		t.Error("changed")
	}
}

// A release is no lease.
func TestRelease(t *testing.T) {
	const releaseDelay = 50 * time.Millisecond
	time.Sleep(releaseDelay) // want `time.Sleep waits a fixed time, not for the condition`
	writeSession()
}
