// Package a sleeps outside a test file, which is not reported.
package a

import (
	"context"
	"time"
)

// Wait sleeps in production code.
func Wait() { time.Sleep(time.Millisecond) }

// Sweeper deletes; Before runs before each delete.
type Sweeper struct{ Before func() }

// Sweep deletes all.
func (s *Sweeper) Sweep() { s.Before() }

// OnSync calls f with each state.
func OnSync(f func(state string)) { f("a") }

// readNow is a seam for tests.
var readNow = func() {}

// Grant is a lease a server gives.
func Grant(seconds int64) (*Lease, error) { return &Lease{TTL: seconds}, nil }

// Lease is a lease.
type Lease struct{ TTL int64 }

// serving runs while the server does.
var serving []func(context.Context)

// discoveryTimeout bounds a discovery request.
var discoveryTimeout = 5 * time.Second
