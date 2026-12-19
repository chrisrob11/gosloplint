package a

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// Not reported: inside t.Cleanup, t.Context() is already cancelled, so a
// cleanup that must still reach a server needs a context of its own.
func createPool(t *testing.T, ctx context.Context) {
	t.Helper()
	_ = query(ctx, "create")
	t.Cleanup(func() {
		_ = query(context.Background(), "delete")
	})
}

// Not reported: a bounded stop after the caller's context is done, the
// net/http Server.Shutdown idiom.
func stopBounded(srv *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func serveUntil(ctx context.Context, srv *http.Server) error {
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return srv.Shutdown(stopCtx)
}

// A timeout that feeds ordinary work is still reported.
func probe() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // want `background: context.Background creates a context from nothing`
	defer cancel()
	return query(ctx, "probe")
}

// Not reported: driver.Conn requires Prepare(query) beside PrepareContext;
// the method cannot be deleted.
type conn struct{}

func (cn *conn) Prepare(query string) (driver.Stmt, error) {
	return cn.PrepareContext(context.Background(), query)
}

func (cn *conn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return nil, ctx.Err()
}

func (cn *conn) Close() error              { return nil }
func (cn *conn) Begin() (driver.Tx, error) { return nil, nil }

var _ driver.Conn = (*conn)(nil)

// Not reported: a context made only to read its type.
type k string

var contextType = reflect.TypeOf(context.WithValue(context.Background(), k("key"), 32))

// Not reported: a sentinel only ever compared, never used as a context.
var noContext = context.Background()

func isUnset(ctx context.Context) bool { return ctx == noContext }

// A process-lifetime root with its cancel func: reported, with the fix
// that fits it.
var backendCtx, endBackend = context.WithCancel(context.Background()) // want `background-global: context.Background in a package-level variable roots a package-level context and its cancel func: a process-lifetime context that any code can end and no caller owns\. Own the lifetime in a server struct`

// A subtest body is a test, not a helper.
func runContract(t *testing.T) {
	t.Run("lease", func(t *testing.T) {
		_ = query(context.Background(), "lease") // want `background-test: context.Background in a test: use t.Context\(\), which is cancelled when the test ends`
	})
}

// Not reported: an io.Writer cannot take a context in Write, so the type
// must hold the one it forwards under.
type forwarder struct {
	ctx     context.Context
	pending []byte
}

func (w *forwarder) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	return len(p), w.forwardLine(p)
}

func (w *forwarder) forwardLine(p []byte) error { return query(w.ctx, string(p)) }

var _ io.Writer = (*forwarder)(nil)

// Reported: the interface it implements (fmt.Stringer) never reads the
// context, so Run could take one.
type Module struct {
	ctx  context.Context // want `struct-field: Module keeps context.Background in its field ctx`
	name string
}

func newModule(name string) Module {
	return Module{ctx: context.Background(), name: name} // want `background: context.Background creates`
}

func (m Module) String() string { return m.name }

// Run runs the module.
func (m Module) Run() error { return query(m.ctx, m.name) }

var _ fmt.Stringer = Module{}

// Not reported: the lease's context is what it gives, cancelled when the
// lease is lost.
type Lease struct {
	ctx     context.Context
	closeFn func()
}

// Context is cancelled when the lease is lost.
func (l *Lease) Context() context.Context { return l.ctx }

// Not reported: a fluent builder captures the context once in its
// constructor, as http.NewRequestWithContext does.
type txn struct {
	ctx  context.Context
	cmps []string
}

func newTxn(ctx context.Context) *txn { return &txn{ctx: ctx} }

func (t *txn) If(cmp string) *txn {
	t.cmps = append(t.cmps, cmp)
	return t
}

func (t *txn) Commit() error { return query(t.ctx, "commit") }

// A queue whose methods could take ctx but use a stored TODO, filled in
// positionally: reported.
type PriorityQueue struct {
	ctx context.Context // want `struct-field: PriorityQueue keeps context.TODO in its field ctx`
	key string
}

func NewPriorityQueue(key string) *PriorityQueue {
	return &PriorityQueue{context.TODO(), key} // want `background: context.TODO creates a context from nothing`
}

// Dequeue takes the first item.
func (q *PriorityQueue) Dequeue() (string, error) { return q.key, query(q.ctx, q.key) }

var _, _, _, _ = createPool, stopBounded, serveUntil, probe
var _, _, _, _ = contextType, isUnset, backendCtx, endBackend
var _, _, _, _ = runContract, newTxn, NewPriorityQueue, newModule
