package a

import (
	"context"
	"net/http"
	"os"
	"testing"
	tm "time"
)

// Reported: a fixed wait, found through an aliased import and in a subtest.
func TestSleeps(t *testing.T) {
	time := tm.Millisecond
	tm.Sleep(time) // want `time.Sleep waits a fixed time, not for the condition, so the test is slow and, on a loaded machine, flaky: poll the condition with a deadline \(a loop on time.Now, or require.Eventually where the module already uses testify\), or wait on a channel or sync.WaitGroup the code signals, or, if the delay is what the test checks, run the test inside synctest.Test, where time.Sleep is instant and deterministic \(fake any network, process or file-watch dependency first: real I/O stops the bubble's clock, so the test hangs\)\. When the test cannot see that state, have the code report it through a hook the test sets\. To show that something does not happen, do not poll: wait for a later event on the same path, then check\. When the delay is the scenario \(slow work, a peer held open\), keep it in a named constant$`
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

// Not reported: a bounded poll counts its tries and leaves when the
// condition holds; that is already the fix.
func TestBoundedPolls(t *testing.T) {
	for i := 0; i < 50 && !ready(); i++ {
		tm.Sleep(10 * tm.Millisecond)
	}
	for range 1000 {
		if ready() {
			return
		}
		tm.Sleep(10 * tm.Millisecond)
	}
	for i := 0; i < 100; i++ {
		if ready() {
			break
		}
		tm.Sleep(20 * tm.Millisecond)
	}
	t.Fatal("never ready")
}

// Reported as poll: a retry loop with neither a deadline nor a count hangs
// until go test's timeout when the condition never holds.
func TestRetriesWithoutADeadline(t *testing.T) {
	for !ready() {
		tm.Sleep(10 * tm.Millisecond) // want `poll: time.Sleep in a retry loop with no deadline: if the condition never holds, the test hangs until go test's timeout kills it, with no message saying what it waited for\. Bound the loop with a deadline .* or use require.Eventually`
	}
	for {
		if ready() {
			break
		}
		tm.Sleep(tm.Millisecond) // want `poll: time.Sleep in a retry loop with no deadline`
	}
	deadline := tm.Now().Add(tm.Second)
	for tm.Now().Before(deadline) {
		go func() {
			tm.Sleep(tm.Millisecond) // want `time.Sleep waits a fixed time`
		}()
	}
}

// Reported: a counted loop that never leaves early, a loop draining its
// own data and a worker that runs until a stop channel pace work rather
// than poll, so the message asks why.
func TestPacedRetries(t *testing.T) {
	for i := 0; i < 3; i++ {
		send()
		tm.Sleep(tm.Millisecond) // want `^time.Sleep spaces the passes of a loop by a fixed time\. .* poll for that with a deadline\. .* set the times the code compares .* When the pace is the scenario .*, keep it`
	}
	b := []byte("frames")
	for len(b) > 0 {
		b = b[1:]
		tm.Sleep(tm.Millisecond) // want `^time.Sleep spaces the passes of a loop by a fixed time\. .* poll for that with a deadline\. .* set the times the code compares .* When the pace is the scenario .*, keep it`
	}
	stop := make(chan struct{})
	for {
		select {
		case <-stop:
			return
		default:
		}
		send()
		tm.Sleep(tm.Millisecond) // want `^time.Sleep spaces the passes of a loop by a fixed time\. .* poll for that with a deadline\. .* set the times the code compares .* When the pace is the scenario .*, keep it`
	}
}

// Reported as wait: the sleep waits for a goroutine the test started.
func TestWaitsForAGoroutine(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		send()
	}()
	tm.Sleep(100 * tm.Millisecond) // want `wait: time.Sleep after starting a goroutine waits a fixed time for it, not for its result, so the test is slow when it passes and flaky on a loaded machine: have the goroutine close a channel or call wg.Done and wait on that, or, run the test inside synctest.Test and call synctest.Wait`
	<-done
}

// Reported as wait, not fake-latency: a method of a harness holding the
// test drives the code under test; it is no fake.
type rewindHarness struct {
	t *testing.T
}

func (h *rewindHarness) giveUp() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-ctx.Done() }()
	tm.Sleep(100 * tm.Millisecond) // want `wait: time.Sleep after starting a goroutine`
	cancel()
}

// Not reported: in a benchmark the sleep is the simulated work measured.
func BenchmarkSlowRig(b *testing.B) {
	run := func(work func()) { work() }
	for range b.N {
		run(func() { tm.Sleep(tm.Millisecond) })
	}
}

// Not reported: a re-exec'd child process modelling a slow exit; no clock
// in the test can fake another process.
func runSlowExitServer() {
	tm.Sleep(1200 * tm.Millisecond)
	os.Exit(0)
}

// Not reported: the pace of a flushed stream is the rate under test.
func TestStreamingSpeed(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		tm.Sleep(20 * tm.Millisecond)
		for range 4 {
			_, _ = w.Write([]byte("data: word\n\n"))
			fl.Flush()
			tm.Sleep(20 * tm.Millisecond)
		}
	})
	_ = h
}

func send() {}

var _ = runSlowExitServer

// Reported as fake-latency: a fake's method and HTTP handlers that simulate
// latency.
type slowStore struct{}

func (slowStore) Get(ctx context.Context, key string) string {
	tm.Sleep(50 * tm.Millisecond) // want `fake-latency: time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: when it holds calls so that they overlap, block each on a channel closed once as many as the test expects are in, or a deadline has passed; when it slows a consumer .*; when it only has to hang, block on a channel the test closes \(or ctx.Done\(\) when it is given a context\); when the delay is the scenario, make it a field or parameter only the tests that need it set, as short as they can bear$`
	return key
}

func slowHandler(w http.ResponseWriter, r *http.Request) {
	tm.Sleep(tm.Second) // want `fake-latency: time.Sleep in a fake makes every test that uses it wait in real time and race the code under test: .* block on a channel the test closes, or r.Context\(\).Done\(\) once the body is read`
}

func TestSlowUpstream(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tm.Sleep(tm.Second) // want `fake-latency: .* block on a channel the test closes, or r.Context\(\).Done\(\) once the body is read`
	})
	rt := func(r *http.Request) (*http.Response, error) {
		tm.Sleep(tm.Second) // want `fake-latency: .* block on a channel the test closes, or r.Context\(\).Done\(\) once the body is read`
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
