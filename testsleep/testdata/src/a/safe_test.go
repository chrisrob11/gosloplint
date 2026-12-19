package a

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// From artex: each test sets the server's delay. Not reported.
func newServer(t *testing.T, delay time.Duration) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(s.Close)
	return s
}

type fixture struct{ registerDelay time.Duration }

// From multica: the delay is a field of the fixture, and one the test holds
// in a local of its own. Not reported.
func TestRegisterRace(t *testing.T) {
	fx := &fixture{}
	slow := 5 * time.Millisecond
	handler := func(w http.ResponseWriter, r *http.Request) {
		delay := fx.registerDelay
		if delay > 0 {
			time.Sleep(delay)
		}
		time.Sleep(slow)
	}
	srv := httptest.NewServer(http.HandlerFunc(handler))
	defer srv.Close()
}

// From caddy: a real server's handler must not be told to use synctest.
func TestDelayedHandlerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond) // want `fake-latency: .* name the delay in the test beside the timeout it is measured against and set one from the other \(delay := timeout / 4\), as short as the test can bear$`
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()
}

func dialLocal(t *testing.T) net.Conn {
	c, err := net.Dial("tcp", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A real socket, through a helper: synctest is not offered.
func TestRealSocket(t *testing.T) {
	c := dialLocal(t)
	time.Sleep(50 * time.Millisecond) // want `time.Sleep waits a fixed time, not for the condition, .* sync.WaitGroup the code signals\. If the sleep shows`
	_ = c.Close()
}

type tcpHandler struct{ idle time.Duration }

// From substrate: the sleep is a part of the timeout the test gave the
// handler, and a real socket rules out a fake clock. Not reported.
func TestIdleTimeoutRefreshes(t *testing.T) {
	const idleTimeout = 80 * time.Millisecond
	h := &tcpHandler{idle: idleTimeout}
	c := dialLocal(t)
	for i := range 3 {
		if i > 0 {
			time.Sleep(idleTimeout / 2)
		}
		_, _ = c.Write([]byte{byte(h.idle)})
	}
}

// From artex: the check passes while nothing has happened, so polling it
// would pass at once.
func TestQuietModeSkipsTheWake(t *testing.T) {
	var calls atomic.Int32
	upload("wake")
	time.Sleep(150 * time.Millisecond) // want `window: the check after this time.Sleep passes while nothing has happened, so polling it would pass at once, .* send a later event through the same path, wait for that one with a deadline, then check, or, run the test inside synctest.Test, .*; when it must come down to this value, poll it with a deadline`
	if calls.Load() != 0 {
		t.Fatalf("woke the planner %d times", calls.Load())
	}
}

// From pinchtab: a peak that must stay under a bound, read before the
// check.
func TestFanOutIsBounded(t *testing.T) {
	var peak atomic.Int32
	const bound = 8
	release := make(chan struct{})
	go upload("burst")
	time.Sleep(100 * time.Millisecond) // want `window: the check after this time.Sleep passes while nothing has happened`
	got := peak.Load()
	close(release)
	if got > bound {
		t.Fatalf("%d at once, want at most %d", got, bound)
	}
}

func TestNothingArrives(t *testing.T) {
	events := make(chan string, 1)
	upload("ignored")
	time.Sleep(50 * time.Millisecond) // want `window: the check after this time.Sleep`
	select {
	case e := <-events:
		t.Errorf("got %s", e)
	default:
	}
}

// A check that fails while nothing has happened waits for the condition.
func TestArrives(t *testing.T) {
	var calls atomic.Int32
	upload("wake")
	time.Sleep(50 * time.Millisecond) // want `time.Sleep waits a fixed time, not for the condition`
	if calls.Load() == 0 {
		t.Fatal("never woke")
	}
}

// From multica: attempts are counted over a window whose real length the
// test measures, so a slow machine widens the bound. Not reported.
func TestBackoffLimitsRetries(t *testing.T) {
	var probes atomic.Int32
	start := probes.Load()
	windowStart := time.Now()
	time.Sleep(160 * time.Millisecond)
	attempts := probes.Load() - start
	window := time.Since(windowStart)
	if limit := int32(window/(20*time.Millisecond)) + 12; attempts > limit {
		t.Errorf("%d probes in %s", attempts, window)
	}
}

// From picoclaw: nothing is checked after the sleep.
func TestHeartbeatStartStop(t *testing.T) {
	s := &spinner{}
	s.Start()
	s.Stop()
	time.Sleep(100 * time.Millisecond) // want `time.Sleep is the last statement of the test, and nothing after it checks what happened meanwhile\. If it lets something end before the test returns .*, wait for that itself .*; if not, delete it$`
}

var _ = newServer

// From magpie: another test starts this one as a child process, which holds
// the lock until it is killed. Not reported.
func TestLockHolder(t *testing.T) {
	path := os.Getenv("FILELOCK_HOLD")
	if path == "" {
		t.Skip("run by TestLockAcrossProcesses")
	}
	_, _ = os.Stdout.WriteString("locked\n")
	time.Sleep(time.Minute)
}

// The same gate with a return. Not reported.
func TestEnvHelper(t *testing.T) {
	if os.Getenv("ENV_HELPER") != "1" {
		return
	}
	_, _ = os.Stdout.WriteString("running\n")
	time.Sleep(30 * time.Second)
}
