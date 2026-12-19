package a

import (
	"context"
	"net/http"
	"testing"

	"github.com/spf13/cobra"
)

func query(ctx context.Context, q string) error { return ctx.Err() }

// Nothing in scope to thread: the plain case.
func load(q string) error {
	return query(context.Background(), q) // want `background: context.Background creates a context from nothing, so no caller can cancel or bound this work: add ctx as the first parameter of load, pass it here, and have each caller pass the one it has; for work that must finish even after the caller gives up or the server stops \(saving state, applying a log entry, undoing a step\), pass context.WithoutCancel\(ctx\) instead\. Nothing in this package calls load: if nothing else in the module does, delete it instead$`
}

// The variable a call initialises is not in scope at the call.
func fresh() error {
	ctx := context.Background() // want `background: context.Background creates a context from nothing`
	return query(ctx, "x")
}

// A named result holds nothing yet, so it is not a context in scope.
func named() (ctx context.Context) {
	ctx = context.Background() // want `background: context.Background creates a context from nothing`
	return ctx
}

// A ctx parameter is in scope, and a closure sees its enclosing func's: a
// goroutine may outlive the call, so detached work keeps its values
// through context.WithoutCancel.
func save(ctx context.Context, q string) error {
	go func() {
		_ = query(context.Background(), q) // want `background-in-scope: context.Background ignores ctx, a context already in scope, in a callback or goroutine that may run after the call returns: use context.WithoutCancel\(ctx\)`
	}()
	return query(ctx, q)
}

// A local context counts too.
func local(parent context.Context) {
	child, cancel := context.WithCancel(parent)
	defer cancel()
	_ = query(context.TODO(), "x") // want `background-in-scope: context.TODO ignores child`
	_ = child
}

// A handler has the request's context.
func handle(w http.ResponseWriter, r *http.Request) {
	_ = query(context.Background(), r.URL.Path) // want `background-in-scope: context.Background ignores r.Context\(\), a context already in scope, and drops its deadline, cancellation and values: pass r.Context\(\) if this work should stop when the caller gives up; if it must finish, or you cannot tell, use context.WithoutCancel\(r.Context\(\)\)`
}

// The context package says never to pass a nil Context, so a fallback for
// one hides a caller's bug.
func fallback(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background() // want `background-nil-fallback: context.Background replaces a nil ctx: the context package says never to pass a nil Context\. First have every caller, tests included, pass one .* then delete the fallback`
	}
	return query(ctx, "x")
}

// Get only calls its Context twin: two names for one function.
func Get(q string) error {
	return GetContext(context.Background(), q) // want `background-wrapper: Get only calls GetContext with context.Background: two names for one function\. Have callers pass their ctx to GetContext and delete Get, or mark Get Deprecated: if it must stay`
}

// GetContext gets q.
func GetContext(ctx context.Context, q string) error { return query(ctx, q) }

// Put is kept for callers of the old API.
//
// Deprecated: use PutContext.
func Put(q string) error {
	return PutContext(context.Background(), q) // not reported: Deprecated says why the twin stays
}

// PutContext puts q.
func PutContext(ctx context.Context, q string) error { return query(ctx, q) }

// An unexported twin has no compatibility to keep.
func fetch(q string) error {
	return fetchCtx(context.Background(), q) // want `background-wrapper: fetch only calls fetchCtx with context.Background: two names for one function\. Have callers pass their ctx to fetchCtx and delete fetch$`
}

func fetchCtx(ctx context.Context, q string) error { return query(ctx, q) }

type store struct{}

// Delete is the database/sql shape, on a method.
func (s *store) Delete(id string) error {
	return s.DeleteContext(context.Background(), id) // want `background-wrapper: Delete only calls DeleteContext`
}

// DeleteContext deletes id.
func (s *store) DeleteContext(ctx context.Context, id string) error { return query(ctx, id) }

// A body that does more than call the twin is not a second name.
func List(q string) error {
	q = "list " + q
	return ListContext(context.Background(), q) // want `background: context.Background creates`
}

// ListContext lists q.
func ListContext(ctx context.Context, q string) error { return query(ctx, q) }

// A cobra command carries the context the root was run with.
var root = &cobra.Command{
	RunE: func(cmd *cobra.Command, args []string) error {
		return query(context.Background(), args[0]) // want `background-cobra: context.Background inside a cobra command: use cmd.Context\(\), .*\. That context is nil until the root command is executed: a test that calls this function directly must give its command one with SetContext$`
	},
}

// An unnamed command parameter gets the conventional name.
var sub = &cobra.Command{
	RunE: func(_ *cobra.Command, args []string) error {
		return query(context.TODO(), args[0]) // want `background-cobra: context.TODO inside a cobra command: use cmd.Context\(\)`
	},
}

// startDB is a test helper in a non-test file, as a testutil package has.
func startDB(tb testing.TB) {
	tb.Helper()
	_ = query(context.Background(), "migrate") // want `background-test: context.Background in a test helper: use tb.Context\(\), which is cancelled when the test ends, just before its Cleanup functions run; where a Cleanup function calls this helper, use context.WithoutCancel\(tb.Context\(\)\)`
}

var warmQuery = "warm"

func init() {
	_ = query(context.Background(), warmQuery) // want `background-init: context.Background in init: init runs on import with no caller to cancel or bound what it starts`
}

// Not reported: init installing a default with nothing configured has no
// work for a caller to cancel.
func init() {
	initObserver(context.Background(), nil, nil, []string{})
}

func initObserver(ctx context.Context, client, telemetry any, levels []string) { _ = ctx }

var opCtx context.Context
var opCancel context.CancelFunc

// A cancellable root for package state: the fix is a struct that owns it.
func init() {
	opCtx, opCancel = context.WithCancel(context.Background()) // want `background-init: context.Background in init roots a package-level context and its cancel func: a process-lifetime context that any code can end and no caller owns\. Own the lifetime in a server struct`
}

var _, _, _, _ = root, sub, load, fresh
var _, _, _, _ = named, save, local, handle
var _, _, _, _ = fallback, fetch, List, startDB
