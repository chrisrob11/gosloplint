package a

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"time"

	"github.com/spf13/cobra"
)

// Fixes that must be safe to follow to the letter, each from real code.

// From caddy: a func type sets the signature, so there is no parameter to
// add, and the context ends with the call. Not reported.
type commandFunc func(args []string) (int, error)

var commands = map[string]commandFunc{"storage": cmdImportStorage, "watch": cmdWatch}

func cmdImportStorage(args []string) (int, error) {
	ctx, cancel := newModuleContext(context.Background())
	defer cancel()
	return 0, query(ctx, args[0])
}

func newModuleContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(ctx)
}

// With nothing to end it, the message says how to bound it, not to add a
// parameter the func type has no room for.
func cmdWatch(args []string) (int, error) {
	return 0, query(context.Background(), args[0]) // want `background: context.Background in cmdWatch, which is used as a func value, so its type is set by what takes it, so do not add a ctx parameter: bound the call with context.WithTimeout`
}

// From radar: Read is io.Reader's, and all it can do is call its
// context-taking twin. Not reported.
type getter struct{ url string }

func (g getter) Read(p []byte) (int, error) { return g.readContext(context.Background(), p) }

func (g getter) readContext(ctx context.Context, p []byte) (int, error) {
	return len(p), query(ctx, g.url)
}

var _ io.Reader = getter{}

type sink struct{ n int }

// Write is io.Writer's: the type owns the context, or the call is bounded.
func (s *sink) Write(p []byte) (int, error) {
	s.n += len(p)
	if err := query(context.Background(), string(p)); err != nil { // want `background: context.Background in Write, whose signature io.Writer sets, so do not add a ctx parameter`
		return 0, err
	}
	s.flush()
	return len(p), nil
}

// flush is only called where no context can be had.
func (s *sink) flush() {
	if err := query(context.Background(), "flush"); err != nil { // want `background: context.Background in flush, whose callers have no context to hand down: an interface or a func type sets their signatures, so do not add a ctx parameter`
		s.n = 0
	}
}

// From substrate: a lock that cannot report that it was not taken must
// wait for it. Not reported.
type keyedMutex struct{}

func (*keyedMutex) Lock(ctx context.Context, key string) error { return ctx.Err() }

// The actor lock itself answers with a bool.
func (*keyedMutex) LockFor(ctx context.Context, key string) bool { return ctx.Err() == nil }

func (t *tracker) lockFor(uid string) { t.locks.LockFor(context.Background(), uid) }

type tracker struct{ locks keyedMutex }

func (t *tracker) lock(uid string) {
	// Lock gives up only when its context is done, which Background never is.
	t.locks.Lock(context.Background(), uid)
}

// A lock whose failure is returned can be given up on: reported.
func (t *tracker) tryLock(uid string) error {
	return t.locks.Lock(context.Background(), uid) // want `background: context.Background creates a context from nothing, so no caller can cancel`
}

// From multica: the goroutine is detached from the request on purpose, so
// the message must not say to pass the caller's ctx to it.
func (t *tracker) generate(task string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // want `background: context.Background creates a context from nothing, in a callback or goroutine that may run after the call returns: add ctx as the first parameter of generate and use context.WithoutCancel\(ctx\), .*\. Do not use ctx itself here`
		defer cancel()
		_ = query(ctx, task)
	}()
}

// A goroutine started on a call of its own is as detached.
func (t *tracker) probe(ctx context.Context) {
	go query(context.Background(), "probe") // want `background-in-scope: context.Background ignores ctx, a context already in scope, in a callback or goroutine that may run after the call returns: use context.WithoutCancel\(ctx\)`
}

// From our own retry loops: once ctx can end, a time.Sleep between tries
// would retry cancelled calls until the loop's own end.
func waitReady(name string) error {
	for range 30 {
		if err := query(context.Background(), name); err == nil { // want `background: .*\. This loop must then stop when ctx ends: replace its time.Sleep\(d\) with select \{ case <-ctx.Done\(\): return; case <-time.After\(d\): \}`
			return nil
		}
		time.Sleep(time.Second)
	}
	return errors.New("not ready")
}

// From tuios and prometheus: a lifetime a value owns, its cancel kept in a
// field, as grpc.NewClient roots a connection's. The ctx in scope bounds
// the dial alone. Not reported.
type client struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func dial(ctx context.Context) (*client, error) {
	c := &client{}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	if err := query(ctx, "dial"); err != nil {
		c.cancel()
		return nil, err
	}
	return c, nil
}

func (c *client) start() {
	var hardCtx context.Context
	hardCtx, c.cancel = context.WithCancel(context.Background())
	go func() { <-hardCtx.Done() }()
}

// From tuios: one call takes the context and its cancel func, and so the
// lifetime. Not reported.
func adopt() *client {
	ctx, cancel := context.WithCancel(context.Background())
	return holdClient(ctx, cancel)
}

func holdClient(ctx context.Context, cancel context.CancelFunc) *client { return &client{ctx, cancel} }

// From caddy: the cancel func is kept, and a deferred function cancels only
// after an error. Not reported.
func (c *client) reload() (err error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		if err != nil {
			cancel()
		}
	}()
	c.cancel = cancel
	return query(ctx, "reload")
}

// A var that holds nothing yet is no context in scope: passing it would
// pass nil.
func lateVar() error {
	var ctx context.Context
	ctx = context.Background() // want `background: context.Background creates a context from nothing`
	return query(ctx, "x")
}

// From pentagi: the request may be what failed, so undoing the upload must
// not depend on it.
func upload(w http.ResponseWriter, r *http.Request) {
	if err := query(r.Context(), "save"); err != nil {
		deleteBlob(context.Background(), r.URL.Path) // want `background-in-scope: context.Background ignores r.Context\(\), a context already in scope, on a path taken after a failure, which may be the caller's context ending: use context.WithoutCancel\(r.Context\(\)\) under a context.WithTimeout`
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func deleteBlob(ctx context.Context, hash string) { _ = ctx }

// From etcd: after a failure the callback's own context may be done, and
// the barrier must still run.
func schedule(run func(func(ctx context.Context))) {
	run(func(ctx context.Context) {
		if err := query(ctx, "compact"); err != nil {
			deleteBlob(context.TODO(), "barrier") // want `background-in-scope: context.TODO ignores ctx, the context this callback is given: use context.WithoutCancel\(ctx\) under a context.WithTimeout, .*: ctx itself would cut the work short, on a path taken after a failure`
		}
	})
}

// A callback whose error is returned stops with its own context.
func each(run func(func(ctx context.Context) error)) {
	run(func(ctx context.Context) error {
		return query(context.Background(), "row") // want `background-in-scope: context.Background ignores ctx, the context this callback is given: use ctx, so that cancelling it stops the call and comes back as the error the callback returns$`
	})
}

// From magpie: ctx was cancelled just above, so it is not one to pass.
func signIn(user string) error {
	ctx, cancel := context.WithTimeout(tagged(context.Background(), user), time.Minute) // want `background: context.Background creates a context from nothing`
	err := query(ctx, "authorize")
	cancel()
	if err != nil {
		return err
	}
	return query(context.Background(), "wait") // want `background: context.Background creates a context from nothing`
}

func tagged(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, userKey{}, &User{Name: user})
}

func afterCancel(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	err := query(ctx, "authorize")
	cancel()
	if err != nil {
		return err
	}
	return query(context.Background(), "wait") // want `background-in-scope: context.Background ignores parent, a context already in scope: pass parent`
}

// Once a context has ended, what comes after needs one that has not.
func drainAfter(ctx context.Context) {
	<-ctx.Done()
	_ = query(context.Background(), "save") // want `background-in-scope: context.Background ignores ctx, a context already in scope, after waiting for a context to end: use context.WithoutCancel\(ctx\) under a context.WithTimeout`
}

func saveOnDone(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			_ = query(context.Background(), "save") // want `background-in-scope: .* on a path taken after a failure, which may be the caller's context ending: use context.WithoutCancel\(ctx\)`
			return
		case <-ticks:
		}
	}
}

// From clusterbox: a value whose Close is deferred here does not outlive
// the call, and its error is returned, so plain ctx is right.
func reconcile(ctx context.Context) error {
	reg, err := openRegistry(context.Background()) // want `background-in-scope: context.Background ignores ctx, a context already in scope: pass ctx, so that cancelling it stops the call and comes back as the error this function returns; for work that must finish even after the caller gives up`
	if err != nil {
		return err
	}
	defer reg.Close()
	return query(ctx, reg.name)
}

type registry struct{ name string }

func (*registry) Close() error { return nil }

func openRegistry(ctx context.Context) (*registry, error) { return &registry{}, ctx.Err() }

// A parsed record is data: it has no use for the context after the call.
func describe(ctx context.Context) (*User, error) {
	u, err := findUser(context.Background()) // want `background-in-scope: context.Background ignores ctx, a context already in scope: pass ctx`
	if err != nil {
		return nil, err
	}
	return u, nil
}

func findUser(ctx context.Context) (*User, error) { return &User{}, ctx.Err() }

// From gastown: the command's context is used where there is a command, and
// tests pass none. Not reported.
func burn(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	if cmd != nil {
		ctx = cmd.Context()
	}
	return query(ctx, "burn")
}

func requestContext(r *http.Request) context.Context {
	if r == nil {
		return context.Background()
	}
	return r.Context()
}

// A command waits for what it starts: a signal should cancel it.
func benchmark(cmd *cobra.Command, args []string) error {
	apply := func() error {
		return query(context.Background(), "put") // want `background-cobra: context.Background inside a cobra command: use cmd.Context\(\), the context the root command was run with\. Under a plain Execute that is context.Background, so nothing else changes; for work that must finish .*, pass context.WithoutCancel\(cmd.Context\(\)\) instead\. Run the root with signal.NotifyContext and ExecuteContext only once every long-running command stops when its context ends: NotifyContext keeps Ctrl-C from ending the process by itself\. That context is nil until`
	}
	return retry(apply)
}

func retry(f func() error) error { return f() }

// An exported function other modules may call keeps its signature.
func Fetch(url string) error {
	if url == "" {
		return errors.New("no url")
	}
	return query(context.Background(), url) // want `background: .* add ctx as the first parameter of Fetch \(if code outside this module calls Fetch, add a variant that takes ctx instead and mark Fetch Deprecated:\), pass it here`
}

// A process kept by the caller still must not end with its ctx.
func launch(name string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), name) // want `background: context.Background creates a context from nothing, in a value the function returns or keeps, which lives past the call: add ctx as the first parameter of launch and use context.WithoutCancel\(ctx\)`
	return cmd
}

type spanKey struct{}

// Not reported: the one write and the one read of a key, in the file that
// declares it. A setter would spread nothing less.
func traceStart(ctx context.Context, next func(context.Context), log func(string)) {
	log("start")
	next(context.WithValue(ctx, spanKey{}, "span"))
}

func traceEnd(ctx context.Context, log func(string)) {
	log("end")
	if span, ok := ctx.Value(spanKey{}).(string); ok {
		log(span)
	}
}

var _, _, _, _ = commands, (*sink).flush, (*tracker).lock, (*tracker).tryLock
var _, _, _, _ = (*tracker).generate, waitReady, dial, (*client).start
var _, _, _, _ = adopt, (*client).reload, lateVar, upload
var _, _, _, _ = schedule, each, signIn, afterCancel
var _, _, _, _ = drainAfter, saveOnDone, reconcile, describe
var _, _, _, _ = burn, requestContext, benchmark, launch
var _, _, _ = traceStart, traceEnd, (*tracker).probe

// From picoclaw: a seam for tests takes its type from the function, so the
// signature is free.
var probeFunc = probeService

func probeService(addr string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // want `background: .* add ctx as the first parameter of probeService`
	defer cancel()
	return query(ctx, addr) == nil
}

// From larkcli: the func type it is handed to is spelled out, and the call
// is already bounded. Not reported.
func verifyVersion(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return query(ctx, path)
}

func prepare(verify func(path string) error) error {
	if verify == nil {
		verify = verifyVersion
	}
	return verify("bin")
}

var _ = prepare

type backgroundProbe struct{ cancel context.CancelFunc }

// From radar: the probe belongs to the manager, whose Close cancels it, and
// no caller has a context it should end with. Not reported.
func (t *tracker) runBackgroundProbe(run *backgroundProbe) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	run.cancel = cancel
	_ = query(ctx, "probe")
}

// The same from radar's attribution cache: the goroutine ends the work, and
// the entry can end it sooner. Not reported, also with a ctx in scope.
func (t *tracker) attribute(ctx context.Context, run *backgroundProbe) error {
	probeCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
	run.cancel = cancel
	go func() {
		defer cancel()
		_ = query(probeCtx, "attribute")
	}()
	return ctx.Err()
}

// Work that ends with the call is not a lifetime of its own.
func (t *tracker) reconcile(ctx context.Context, run *backgroundProbe) error {
	runCtx, cancel := context.WithCancel(context.Background()) // want `background-in-scope: `
	defer cancel()
	run.cancel = cancel
	return query(runCtx, "reconcile")
}

var _, _, _, _ = (*tracker).lockFor, (*tracker).runBackgroundProbe, (*tracker).attribute, (*tracker).reconcile

// From gastown: a RunE function's signature is cobra's, but its command
// carries a context, so the helper it calls has one to take.
var agentState = &cobra.Command{RunE: runAgentState}

func runAgentState(cmd *cobra.Command, args []string) error {
	return setLabels(args)
}

func setLabels(labels []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // want `background: .* add ctx as the first parameter of setLabels`
	defer cancel()
	return query(ctx, labels[0])
}

var _ = agentState

// From caddy: the func is wired to a command where cmd is in scope, and the
// func type it is wired as has no room for a context. The call already ends
// with the command. Not reported.
func wireImport(cmd *cobra.Command) {
	cmd.RunE = asRunE(importStorage)
}

func asRunE(f func(flags string) error) func(*cobra.Command, []string) error {
	return func(_ *cobra.Command, args []string) error { return f(args[0]) }
}

func importStorage(flags string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	return query(ctx, flags)
}

var _ = wireImport
