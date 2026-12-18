package a

import (
	"context"
	"net/http"
	"testing"
	tm "time"
)

// Reported: a fixed wait, found through an aliased import and in a subtest.
func TestSleeps(t *testing.T) {
	time := tm.Millisecond
	tm.Sleep(time) // want `time.Sleep waits a fixed time, not for the condition, so the test is slow when it passes and flaky on a loaded machine: poll the condition with a deadline \(require.Eventually, or a loop on time.Now\), wait on a channel or sync.WaitGroup the code signals, or, if the delay is what the test checks, run the test inside synctest.Test so it runs instantly and deterministically`
	t.Run("nested", func(t *testing.T) {
		tm.Sleep(tm.Second) // want `time.Sleep waits a fixed time`
	})
}

// Not reported: a local func and a method named Sleep are not time.Sleep.
func TestNotSleeps(t *testing.T) {
	sleep := func(d tm.Duration) {}
	sleep(tm.Second)
	var s sleeper
	s.Sleep(tm.Second)
}

type sleeper struct{}

func (sleeper) Sleep(tm.Duration) {}

// Not reported: polling loops with a deadline, the hand-written form of
// require.Eventually.
func TestPollsWithADeadline(t *testing.T) {
	deadline := tm.Now().Add(tm.Second)
	for tm.Now().Before(deadline) {
		tm.Sleep(tm.Millisecond)
	}
	start := tm.Now()
	for !ready() {
		if tm.Since(start) > tm.Second {
			t.Fatal("not ready")
		}
		tm.Sleep(tm.Millisecond)
	}
	for !ready() {
		if tm.Until(deadline) < 0 {
			t.Fatal("not ready")
		}
		tm.Sleep(tm.Millisecond)
	}
	timeout := tm.After(tm.Second)
	for !ready() {
		select {
		case <-timeout:
			t.Fatal("not ready")
		default:
			tm.Sleep(tm.Millisecond)
		}
	}
	timer := tm.NewTimer(tm.Second)
	for {
		select {
		case <-timer.C:
			t.Fatal("not ready")
		default:
		}
		if ready() {
			break
		}
		tm.Sleep(tm.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), tm.Second)
	defer cancel()
	for ctx.Err() == nil && !ready() {
		tm.Sleep(tm.Millisecond)
	}
}

// Reported: a loop bounded by a count keeps no deadline, and a goroutine
// started in a polling loop is not the loop.
func TestRetriesWithoutADeadline(t *testing.T) {
	for i := 0; i < 50 && !ready(); i++ {
		tm.Sleep(10 * tm.Millisecond) // want `time.Sleep waits a fixed time`
	}
	deadline := tm.Now().Add(tm.Second)
	for tm.Now().Before(deadline) {
		go func() {
			tm.Sleep(tm.Millisecond) // want `time.Sleep waits a fixed time`
		}()
	}
}

// Reported as fake-latency: a fake's method and HTTP handlers that simulate
// latency.
type slowStore struct{}

func (slowStore) Get(ctx context.Context, key string) string {
	tm.Sleep(50 * tm.Millisecond) // want `fake-latency: time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: block on a channel the test closes \(or ctx.Done\(\) when it is given a context\), so the fake is deterministic and costs no wall-clock time`
	return key
}

func slowHandler(w http.ResponseWriter, r *http.Request) {
	tm.Sleep(tm.Second) // want `fake-latency: time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: block on r.Context\(\).Done\(\) or a channel the test closes, so the fake`
}

func TestSlowUpstream(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tm.Sleep(tm.Second) // want `fake-latency: .* block on r.Context\(\).Done\(\)`
	})
	rt := func(r *http.Request) (*http.Response, error) {
		tm.Sleep(tm.Second) // want `fake-latency: .* block on r.Context\(\).Done\(\)`
		return nil, nil
	}
	_, _, _ = h, rt, slowHandler
	_ = slowStore{}.Get(context.Background(), "k")
}

// Reported as the core case: a testify suite's test method is a test, not a
// fake.
type storeSuite struct{}

func (s *storeSuite) TestExpiry() {
	tm.Sleep(tm.Second) // want `time.Sleep waits a fixed time`
}

func ready() bool { return true }
