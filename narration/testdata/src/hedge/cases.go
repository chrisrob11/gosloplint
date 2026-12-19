package hedge

import (
	"errors"
	"net/http"
)

// From etcd, prometheus and gh-aw: "for simplicity" that justifies a
// design choice names no corner cut, and is not reported.

// Invoke calls through once when no retry is set.
func Invoke(max int, call func() error) error {
	// short circuit for simplicity, and avoiding allocations.
	if max == 0 {
		return call()
	}
	return nil
}

// Timestamps holds start timestamps.
type Timestamps struct {
	// Floats stores start timestamps for float samples.
	// NB: for simplicity, this is also used in instant-vector functions.
	Floats []int64
}

var table = []struct {
	name     string
	validate func(*Timestamps) // Using Timestamps for simplicity
}{}

// From gastown: a hedge about an unused parameter is fixed by dropping it.
func windowExists(_ *Timestamps, session string) bool { // t unused: direct exec for simplicity // want `hedge: "for simplicity" excuses a parameter the code does not use: drop it from the signature and its callers; if an interface or a callback type fixes the signature, say which instead`
	return session != ""
}

type server struct{}

func writeJSON(w http.ResponseWriter, code int, v any) { w.WriteHeader(code) }

// From artex: a stub handler that answers success.
// gc is a no-op stub (GC not yet implemented in the new store). // want `hedge: "not yet implemented" hedges, and gc reports success: a stub must fail until it is written, so no caller takes it for done: return an error, or 501 Not Implemented from an HTTP handler; or write the code`
func (s *server) gc(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"removed": 0})
}

// From gastown: a stub that already fails gets the plain hedge message.
// Watch is not yet implemented for this adapter. // want `hedge: "not yet implemented" hedges: write the code the comment promises`
func Watch() (<-chan int, error) {
	return nil, errors.New("adapter not yet implemented")
}

// export answers 501 already.
// Export is not yet implemented. // want `hedge: "not yet implemented" hedges: write`
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "export", http.StatusNotImplemented)
}

// From hugo and prometheus: a "for now" in a block with a TODO(owner) is
// tracked.
var sources = map[string]int{
	"exif": 1, // For now. TODO(bep)
}

// Ingest drops bad exemplars.
func Ingest() {
	// TODO(bwplotka): Add strict mode which would roll back everything.
	// For now we keep the released flow of dropping them without rollback.
}

// From multica and substrate: a state the program tracks, not the code.

// rejectDenied answers true when the account is deleted, is temporarily
// disabled, or is outside the allowlist.
func rejectDenied() bool { return false }

// Dialer dials agents.
type Dialer struct {
	// getNode tells a deleted node from an agent that is only missing for now.
	getNode func(string) error
}

// From gh-aw: a branch kept for later is deleted, not tracked.
func Decode(expectError bool) {
	if expectError {
		// For now, we don't expect errors, but this is for future validation // want `temporary: "For now" keeps code for a need to come: if nothing exercises it today \(a branch no case takes, a field no row sets\), delete it, and add it back with the code that needs it`
		return
	}
}

// Skipped is temporarily disabled while the driver flakes. // want `temporary: "temporarily disabled" marks the code temporary`
func Skipped() {}

// From prometheus: "probably enough" on a capacity hint is an estimate
// nothing can test.
func Attrs() []string {
	f := make([]string, 0, 16) // Probably enough up front to not need to reallocate on append.
	return f
}

var _, _, _ = table, sources, windowExists
