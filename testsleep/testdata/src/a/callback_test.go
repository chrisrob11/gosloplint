package a

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// From substrate: a hook of the code under test, whose delay shows that the
// sweep is concurrent.
func TestSweepsConcurrently(t *testing.T) {
	s := &Sweeper{}
	s.Before = func() { time.Sleep(50 * time.Millisecond) } // want `fake-latency: time.Sleep in a fake .*: when it holds calls so that they overlap, count them in and block each on a channel closed once as many as the test expects are in, or a deadline has passed; when it slows a consumer so that work queues up, block its first call on a channel until the test has sent all the queue can take; .* name the delay in the test`
	start := time.Now()
	s.Sweep()
	if time.Since(start) > time.Second {
		t.Error("not concurrent")
	}
}

type fakeFleet struct{ onRange func(q string) error }

func (f *fakeFleet) Range(q string) error { return f.onRange(q) }

// From radar: a hook of a fake; no clock is compared.
func TestFleetSharesOneLimiter(t *testing.T) {
	var inFlight atomic.Int32
	q := &fakeFleet{
		onRange: func(q string) error {
			inFlight.Add(1)
			time.Sleep(10 * time.Millisecond) // want `fake-latency: time.Sleep in a fake .* when it holds calls so that they overlap`
			inFlight.Add(-1)
			return nil
		},
	}
	_ = q.Range("a")
	if inFlight.Load() != 0 {
		t.Fatal("still in flight")
	}
}

// From tuios: a deliberately slow reader, so that broadcasts queue up.
func TestBroadcastsKeepTheirOrder(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	OnSync(func(state string) {
		time.Sleep(time.Millisecond) // want `fake-latency: time.Sleep in a fake .* when it slows a consumer so that work queues up`
		mu.Lock()
		seen = append(seen, state)
		mu.Unlock()
	})
	old := readNow
	readNow = func() { time.Sleep(20 * time.Millisecond) } // want `fake-latency: time.Sleep in a fake`
	defer func() { readNow = old }()
	if len(seen) != 1 {
		t.Fatal(seen)
	}
}

// A test table's func is the test's own body, not a hook.
func TestTable(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func()
	}{
		{name: "late", run: func() {
			upload("a")
			time.Sleep(50 * time.Millisecond) // want `^time.Sleep waits a fixed time, not for the condition`
		}},
	} {
		tc.run()
		upload(tc.name)
	}
}

type world struct{ rows atomic.Int32 }

func (w *world) count(t *testing.T) int32 { t.Helper(); return w.rows.Load() }

// From multica: a helper given the test, not a fake: it polls with no
// deadline.
func (w *world) waitForRow(t *testing.T) {
	t.Helper()
	for {
		n := w.count(t)
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond) // want `poll: time.Sleep in a retry loop with no deadline`
	}
}

type group struct{ wg sync.WaitGroup }

func (g *group) Go(f func() error) { go func() { _ = f() }() }

// From etcd. Not reported: the sleep is the pace of a load loop, which ends
// when the context ends its call.
func TestWatchUnderLoad(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	g := &group{}
	g.Go(func() error {
		for {
			if err := snapshot(ctx); err != nil {
				if strings.Contains(err.Error(), "deadline") {
					return nil
				}
				return err
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	time.Sleep(30 * time.Millisecond) // want `wait: time.Sleep after starting a goroutine`
	upload("a")
}

// From magpie. Not reported: a fake CLI that takes a while over each line.
func readSlowly(in string, out chan<- string) {
	sc := bufio.NewScanner(strings.NewReader(in))
	for sc.Scan() {
		if sc.Text() == "" {
			continue
		}
		time.Sleep(50 * time.Millisecond)
		out <- sc.Text()
	}
}

// From substrate: the goroutine only puts the cancel off.
func TestWaitIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond) // want `^time.Sleep in a goroutine puts cancel\(\) off by a fixed time, .*: call cancel\(\) from a point that code reaches mid-wait .* give the code context.WithTimeout\(ctx, d\)`
		cancel()
	}()
	if snapshot(ctx) != nil {
		t.Fatal("cancelled early")
	}
}

// From etcd. Not reported: the server gives the TTL the test sleeps for.
func TestLeaseOutlivesQuorum(t *testing.T) {
	lease, err := Grant(4)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Duration(lease.TTL-2) * time.Second)
	upload("a")
}

// From etcd: the timeout bounds a wait, as the comment says.
func TestMemberAdd(t *testing.T) {
	const applyTimeout = time.Second
	upload("member")
	// wait for membership reconfiguration apply
	time.Sleep(applyTimeout) // want `^time.Sleep waits a fixed time, not for the condition`
	upload("a")
}

// From beads: the same second as the sleep above it, which says why.
func TestStartIsStampedOnce(t *testing.T) {
	first := writeSession()
	time.Sleep(1100 * time.Millisecond) // DATETIME is second-granular // want `timestamp: a time.Sleep of just over a second .* when the code stamps its own times`
	upload("a")
	time.Sleep(1100 * time.Millisecond) // want `timestamp: a time.Sleep of just over a second`
	if writeSession() != first {
		t.Fatal("moved")
	}
}

// Not reported: the test names the delay beside the timeout it is a part of.
func TestReplyWithinBudget(t *testing.T) {
	const budget = 400 * time.Millisecond
	const reply = budget / 4
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(reply)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := &http.Client{Timeout: budget}
	_, _ = c.Get(srv.URL)
}

var _, _ = readSlowly, (*world).waitForRow
