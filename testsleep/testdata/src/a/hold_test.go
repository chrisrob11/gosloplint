package a

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const fetchTimeout = 50 * time.Millisecond

// From larkcli: the handler sleeps past the client's timeout so the client
// gives up; blocking on the request's context ends when the client does.
func TestFetchTimesOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(fetchTimeout + 500*time.Millisecond) // want `fake-latency: this handler sleeps past a timeout so the client gives up first: block on r.Context\(\).Done\(\) instead`
	}))
	defer srv.Close()
	c := &http.Client{Timeout: fetchTimeout}
	if _, err := c.Get(srv.URL); err == nil {
		t.Fatal("no timeout")
	}
}

// From pinchtab: the test is named for the timeout the handler outlasts.
func TestSendWebhookTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond) // want `fake-latency: this handler sleeps past a timeout so the client gives up first`
		w.WriteHeader(200)
	}))
	defer srv.Close()
	c := &http.Client{Timeout: 10 * time.Millisecond}
	_, _ = c.Get(srv.URL)
}
