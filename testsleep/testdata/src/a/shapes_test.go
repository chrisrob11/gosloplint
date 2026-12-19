package a

import (
	"errors"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

// A poll in a goroutine cannot call t.Fatal: the message says to report
// through a channel the test waits on, or t.Error and return.
func TestDrainOrdering(t *testing.T) {
	var called atomic.Bool
	release := make(chan struct{})
	go func() {
		for !called.Load() {
			time.Sleep(5 * time.Millisecond) // want `poll: time.Sleep in a retry loop with no deadline, in a goroutine: if the condition never holds, the goroutine spins until go test's timeout kills the test, and t.Fatal cannot end it from here, since FailNow must run on the test's goroutine\. Bound the loop with a deadline and report through a channel the test goroutine waits on .*, or call t.Error and return`
		}
		close(release)
	}()
	called.Store(true)
	<-release
}

// Not reported: a loop bounded by an attempt counter, with an assertion
// after it, is a bounded poll.
func TestPromoteRetries(t *testing.T) {
	var err error
	attempt := 0
	for attempt < 3 {
		err = promote()
		if err == nil || !errors.Is(err, errNotInSync) {
			break
		}
		time.Sleep(100 * time.Millisecond)
		attempt++
	}
	if err != nil {
		t.Fatal(err)
	}
}

var errNotInSync = errors.New("not in sync")

func promote() error { return nil }

// Not reported: a fake whose delay is a field, zero unless a test sets
// it, read directly, through a local, or through a computed due time.
type mockUnitOfWork struct {
	commitDelay time.Duration
}

func (m *mockUnitOfWork) Commit() error {
	if m.commitDelay > 0 {
		time.Sleep(m.commitDelay)
	}
	return nil
}

type fakeQuerier struct {
	readDelay time.Duration
}

func (f *fakeQuerier) GetFlow() int {
	delay := f.readDelay
	time.Sleep(delay)
	return 1
}

var plainQuerier = &fakeQuerier{} // a test that builds the fake without the delay

type pacedReader struct {
	started time.Time
	read    int64
	rate    int64
}

func (p *pacedReader) Read(b []byte) (int, error) {
	p.read += int64(len(b))
	if p.rate > 0 {
		due := p.started.Add(time.Duration(p.read * int64(time.Second) / p.rate))
		if wait := time.Until(due); wait > 0 {
			time.Sleep(wait)
		}
	}
	return len(b), nil
}

// A fake with a fixed delay is reported; one whose delay is a field is
// not, also when every test sets it.
type slowFake struct{ delay time.Duration }

func (s *slowFake) Get() int {
	time.Sleep(50 * time.Millisecond) // want `fake-latency: time.Sleep in a fake`
	return int(s.delay)
}

type chunkReader struct {
	delay time.Duration
	count int
}

func (p *chunkReader) Read(b []byte) (int, error) {
	time.Sleep(p.delay)
	p.count--
	return len(b), nil
}

var slowBody = &chunkReader{delay: time.Second, count: 8}

// Not reported: a helper process parks its main goroutine with a pending
// timer; it waits for nothing.
func runHangingServer() {
	go func() {}()
	for {
		time.Sleep(time.Hour)
	}
}

// Not reported: the sleep implements the testscript sleep command.
var scriptCmds = testscript.Params{Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
	"sleep": func(ts *testscript.TestScript, neg bool, args []string) {
		i, _ := strconv.Atoi(args[0])
		time.Sleep(time.Duration(i) * time.Second)
	},
}}

// Not reported: tests that run only with credentials for a remote API,
// where no clock can be faked and the server's timestamps need a gap.
func SkipWithoutTenantAccessToken(t *testing.T) {
	if os.Getenv("TENANT_ACCESS_TOKEN") == "" {
		t.Skip("no token")
	}
}

func TestDriveDuplicateRemote(t *testing.T) {
	SkipWithoutTenantAccessToken(t)
	upload("first")
	time.Sleep(1200 * time.Millisecond)
	upload("second")
}

func TestLiveSearch(t *testing.T) {
	if _, ok := os.LookupEnv("SEARCH_API_KEY"); !ok {
		t.Skipf("set %s to run", "SEARCH_API_KEY")
	}
	upload("doc")
	time.Sleep(2 * time.Second)
}

func upload(string) {}

// Reported as timestamp: a sleep of a millisecond or a few in straight-line
// code only lets the clock tick between two steps.
func TestQueueOrder(t *testing.T) {
	upload("expired")
	time.Sleep(time.Millisecond) // want `timestamp: a time.Sleep of a few milliseconds only lets the clock tick between two steps, so the test depends on the clock's resolution .*: set the times the code compares explicitly \(a timestamp field, a now func the test controls, os.Chtimes for a file\), also for a TTL that must run out; when the code stamps its own times and takes none, loop until time.Now\(\), cut to the precision it keeps, is after the last one, .*; if it waits for something to happen, wait on that instead`
	upload("fresh")
	time.Sleep(5 * time.Millisecond) // want `timestamp: a time.Sleep of a few milliseconds`
	upload("fresher")
	time.Sleep(20 * time.Millisecond) // want `time.Sleep waits a fixed time`
	upload("freshest")
}

var _, _, _, _ = runHangingServer, scriptCmds, plainQuerier, slowBody

// Reported as the core case: a short sleep in a callback the code under
// test runs simulates work; a loop growing a total by what it sent paces
// data rather than counting tries.
func TestPoolHoldsSlots(t *testing.T) {
	runPool(func() error {
		time.Sleep(5 * time.Millisecond) // want `time.Sleep waits a fixed time`
		return nil
	})
	t.Run("sub", func(t *testing.T) {
		upload("a")
		time.Sleep(time.Millisecond) // want `timestamp: a time.Sleep of a few milliseconds`
	})
	sent, total := 0, 64
	for sent < total {
		if err := sendChunk(); err != nil {
			return
		}
		sent += 8
		time.Sleep(time.Millisecond) // want `time.Sleep waits a fixed time`
	}
}

func runPool(f func() error) { _ = f() }

func sendChunk() error { return nil }
