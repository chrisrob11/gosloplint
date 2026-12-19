package a

import (
	"context"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// From pinchtab: the tabs only need creation times that differ.
func TestTabsKeepTheirOrder(t *testing.T) {
	for _, id := range []string{"a", "b", "c"} {
		upload(id)
		time.Sleep(2 * time.Millisecond) // want `^time.Sleep spaces the passes of a loop by a fixed time`
	}
}

// From etcd: faults on a schedule.
func TestPartitions(t *testing.T) {
	go upload("load")
	for range 5 {
		time.Sleep(time.Second) // want `^time.Sleep spaces the passes of a loop by a fixed time`
		upload("partition")
		time.Sleep(time.Second) // want `^time.Sleep spaces the passes of a loop by a fixed time`
		upload("recover")
	}
}

// A pass that checks what it waited for is a wait.
func TestEachCase(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		upload(id)
		time.Sleep(50 * time.Millisecond) // want `^time.Sleep waits a fixed time, not for the condition`
		if id == "" {
			t.Fatal("no id")
		}
	}
}

// From etcd: the loop goes round only to try again, with nothing to end it.
func TestAddsMember(t *testing.T) {
	for {
		if err := sendChunk(); err != nil {
			if err.Error() == "unhealthy" {
				time.Sleep(time.Second) // want `poll: time.Sleep in a retry loop with no deadline`
				continue
			}
		}
		break
	}
}

// From magpie: the hold is what the test measures, and a longer one passes
// too. Not reported.
func TestMaskingTimeIsKept(t *testing.T) {
	const hold = 120 * time.Millisecond
	entered, let := make(chan struct{}), make(chan struct{})
	go func() {
		<-entered
		time.Sleep(hold)
		close(let)
	}()
	start := time.Now()
	close(entered)
	<-let
	if masking := time.Since(start).Milliseconds(); masking < hold.Milliseconds() {
		t.Fatalf("masking %d ms", masking)
	}
}

// From etcd: the delay varies on purpose. Not reported.
func TestRobustness(t *testing.T) {
	go func() {
		time.Sleep(randomizeTime(time.Second, time.Millisecond))
		_ = sendChunk()
	}()
}

func randomizeTime(base, jitter time.Duration) time.Duration {
	return base + time.Duration(rand.Int63n(int64(jitter)))
}

func write(t *testing.T, name, text string) {
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// From magpie: only the file's mtime must move on.
func TestEditedCopyWins(t *testing.T) {
	name := filepath.Join(t.TempDir(), "SKILL.md")
	write(t, name, "one")
	time.Sleep(20 * time.Millisecond) // want `timestamp: this time.Sleep before a file is written gives the file a later mtime, .* set its mtime past the last one with os.Chtimes; if it waits for something to start`
	write(t, name, "two")
	upload(name)
}

type fakeReporter struct{ reports []string }

func (f *fakeReporter) sent() []string { return f.reports }

// From substrate and multica: the count was already right before the sleep.
func TestHoldsBack(t *testing.T) {
	r := &fakeReporter{}
	upload("first")
	time.Sleep(50 * time.Millisecond) // want `window: the check after this time.Sleep passes while nothing has happened`
	if got := len(r.sent()); got != 1 {
		t.Fatalf("reports = %d, want only the 1 failed attempt", got)
	}
	time.Sleep(50 * time.Millisecond) // want `window: `
	if got := len(r.sent()); got != 0 {
		t.Fatalf("reports = %d", got)
	}
	// This count may have to come up to 2 first: poll it.
	time.Sleep(50 * time.Millisecond) // want `^time.Sleep waits a fixed time`
	if got := len(r.sent()); got != 2 {
		t.Fatalf("reports = %d, want 2", got)
	}
}

// From radar: no second poll comes.
func TestNotPolledAgain(t *testing.T) {
	var polls atomic.Int64
	go upload("poll")
	time.Sleep(100 * time.Millisecond) // want `window: `
	if n := polls.Load(); n != 1 {
		t.Fatalf("polled %d times with nothing changed, want 1", n)
	}
}

// From magpie: a hook in a list is a fake as much as one set alone.
func TestEndWaitsForLoops(t *testing.T) {
	old := serving
	serving = append([]func(context.Context){func(ctx context.Context) {
		<-ctx.Done()
		time.Sleep(300 * time.Millisecond) // want `fake-latency: time.Sleep in a fake`
	}}, old...)
	t.Cleanup(func() { serving = old })
}

// From radar: one client must give up and one must not, and the delay is
// set from the timeout the test chose. Not reported.
func TestOnlyDiscoveryTimesOut(t *testing.T) {
	discoveryTimeout = 25 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(3 * discoveryTimeout)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
}
