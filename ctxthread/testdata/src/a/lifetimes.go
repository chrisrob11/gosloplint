package a

import (
	"a/ctxkeys"
	"context"
	"net/http"
	"os/exec"
	"time"
)

// Not reported: a nil field or global settled by a fallback is the type's
// own unset state, not a nil a caller passed.

type Compiler struct{ ctx context.Context }

func (c *Compiler) fetch() error {
	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return query(ctx, "fetch")
}

type streamReader struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// start lazily roots the reader's own lifetime, ended by stop.
func (cr *streamReader) start() {
	if cr.ctx == nil {
		cr.ctx, cr.cancel = context.WithCancel(context.Background())
	}
}

var server struct{ ctx context.Context }

func serveBili() error {
	parent := server.ctx
	if parent == nil {
		parent = context.Background()
	}
	return query(parent, "serve")
}

// An async callback has its own context parameter: that is the one to use,
// as the call's ctx is likely done when it runs.
func executeTools(ctx context.Context, run func(cb func(context.Context, string))) {
	callback := func(_ context.Context, result string) {
		_ = query(context.Background(), result) // want `background-in-scope: context.Background ignores the context this callback is given: name that parameter ctx \(now _\) and use context.WithoutCancel\(ctx\), which keeps its values and trace but not its cancellation: ctx itself would cut the work short, in a callback that may run once ctx is done`
	}
	run(callback)
	_ = ctx
}

// A process the function returns outlives the request: lead with
// WithoutCancel, as CommandContext(ctx) would kill it when ctx ends.
func startRun(ctx context.Context, name string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(context.Background(), name) // want `background-in-scope: context.Background ignores ctx, a context already in scope, in a value the function returns or keeps, which lives past the call: use context.WithoutCancel\(ctx\)`
	return cmd, query(ctx, name)
}

// Not reported: context.AfterFunc already ties ctx to the handshake, and
// the stream is detached on purpose after it.
func newSSE(ctx context.Context, url string) (*http.Request, func(), error) {
	streamCtx, cancel := context.WithCancel(context.Background())
	stop := context.AfterFunc(ctx, cancel)
	req, err := http.NewRequestWithContext(streamCtx, http.MethodGet, url, nil)
	return req, func() { stop(); cancel() }, err
}

// A helper that builds a teardown context: t.Context() would already be
// cancelled when cleanup runs, so it should derive from WithoutCancel.

// CleanupContext returns a bounded context for teardown operations.
func CleanupContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), time.Minute) // want `background: context.Background creates a context from nothing, in cleanup, which must run even once the caller's context ends: add ctx as the first parameter of CleanupContext .* and use context.WithoutCancel\(ctx\), which keeps its values and trace but not its cancellation\. Do not use ctx itself here`
}

// Not reported: the root of a config generation, whose cancel lives with
// the config until the next one replaces it.

type genContext struct {
	context.Context
	cfg *genConfig
}

type genConfig struct{ cancel context.CancelCauseFunc }

func newGenContext(c genContext) (genContext, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(c.Context)
	return genContext{Context: ctx, cfg: c.cfg}, cancel
}

func loadGeneration(cfg *genConfig) error {
	ctx, cancelCause := newGenContext(genContext{Context: context.Background(), cfg: cfg})
	cfg.cancel = cancelCause
	return query(ctx, "load")
}

// A key of the module's key type declared here gets its setter here: one
// in package ctxkeys would import this package back.
const handleResponseKey ctxkeys.Key = "handle_response"

func handleResponse(w http.ResponseWriter, r *http.Request, next http.Handler, hrc string) {
	ctx := r.Context()
	ctx = context.WithValue(ctx, handleResponseKey, hrc)     // want `withvalue-outside-setter: context.WithValue outside a setter spreads the key and its value's type: add a small func beside the key's declaration \(withX`
	ctx = context.WithValue(ctx, handleResponseKey, hrc+"!") // want `withvalue-outside-setter: context.WithValue outside a setter`
	next.ServeHTTP(w, r.WithContext(ctx))
}

var _, _, _ = (*Compiler).fetch, (*streamReader).start, serveBili
var _, _, _, _ = executeTools, startRun, newSSE, loadGeneration
var _ = handleResponse
