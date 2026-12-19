package a

import (
	"context"
	"net/http"
	"os/exec"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// "Pass ctx" would pass nil here: the nil branch is a fallback, reported
// as one.
func orBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background() // want `background-nil-fallback: context.Background replaces a nil ctx`
	}
	return ctx
}

func cleanupKey(ctx context.Context, key string) error {
	cleanupCtx := context.Background() // want `background-nil-fallback: context.Background replaces a nil ctx`
	if ctx != nil {
		cleanupCtx = context.WithoutCancel(ctx)
	}
	return query(cleanupCtx, key)
}

func elseArm(ctx context.Context) error {
	var run context.Context
	if ctx != nil {
		run = ctx
	} else {
		run = context.TODO() // want `background-nil-fallback: context.TODO replaces a nil ctx`
	}
	return query(run, "x")
}

// A closure returned to run after the call: ctx may be cancelled by then,
// so WithoutCancel leads.
func react(ctx context.Context, id string) (func(), error) {
	undo := func() {
		_ = query(context.Background(), id) // want `background-in-scope: context.Background ignores ctx, a context already in scope, in a closure that runs after the call returns: use context.WithoutCancel\(ctx\), which keeps its values and trace but not its cancellation`
	}
	return undo, query(ctx, id)
}

func later(ctx context.Context) func() error {
	return func() error {
		return query(context.TODO(), "later") // want `background-in-scope: context.TODO ignores ctx, a context already in scope, in a closure that runs after the call returns: use context.WithoutCancel\(ctx\)`
	}
}

// Stopping the process ends the request's context part way.
func handleStop(w http.ResponseWriter, r *http.Request) {
	exitProcess(context.Background()) // want `background-in-scope: context.Background ignores r.Context\(\), a context already in scope, in a call that shuts down what the context belongs to: use context.WithoutCancel\(r.Context\(\)\)`
}

func exitProcess(ctx context.Context) { _ = ctx }

// Deferred cleanup must run even when ctx is cancelled.
func withTx(ctx context.Context) error {
	defer rollback(context.Background()) // want `background-in-scope: context.Background ignores ctx, a context already in scope, in cleanup, which must run even once the caller's context ends: use context.WithoutCancel\(ctx\) under a context.WithTimeout`
	return query(ctx, "tx")
}

func rollback(ctx context.Context) { _ = ctx }

// Not reported: a lifetime the struct owns, its cancel stored in a struct
// literal, a field or a map. Taking one caller's ctx would tie a shared
// lifetime to whichever caller came first.
type activation struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type proxy struct {
	active map[string]*activation
	stop   context.CancelFunc
	cancel map[string]context.CancelFunc
}

func (p *proxy) activationLocked(id string) *activation {
	a := p.active[id]
	if a == nil {
		ctx, cancel := context.WithCancel(context.Background())
		a = &activation{ctx: ctx, cancel: cancel}
		p.active[id] = a
	}
	return a
}

func (p *proxy) watch() {
	ctx, cancel := context.WithCancel(context.Background())
	p.stop = cancel
	go func() { <-ctx.Done() }()
}

func (p *proxy) watchKey(id string) {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel[id] = cancel
	go func() { <-ctx.Done() }()
}

func (a *activation) restart() {
	a.ctx, a.cancel = context.WithCancel(context.Background())
}

// A cancel the function defers is a per-call lifetime: reported.
func perCall() error {
	ctx, cancel := context.WithCancel(context.Background()) // want `background: context.Background creates a context from nothing`
	defer cancel()
	return query(ctx, "x")
}

// Not reported: a nil context an options struct leaves unset, and one a
// third-party API hands out nil, take a default.
type Options struct {
	Ctx context.Context
}

func newDispatcher(opts Options) error {
	if opts.Ctx == nil {
		opts.Ctx = context.Background()
	}
	return query(opts.Ctx, "dispatch")
}

type JavaScriptOptions struct {
	Context context.Context
}

type javascript struct{ options *JavaScriptOptions }

func (j *javascript) parse(src string) error {
	ctx := j.options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	return query(ctx, src)
}

func fire(entry *logrus.Entry) error {
	ctx := entry.Context
	if ctx == nil {
		ctx = context.Background()
	}
	return query(ctx, "fire")
}

func install(c *cobra.Command) error {
	ctx := c.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return query(ctx, "install")
}

// Not reported: Transform is required by an exported interface of this
// package, beside TransformWithContext.
type Transformer interface {
	Transform() error
	TransformWithContext(ctx context.Context) error
}

type adapter struct{}

func (r adapter) Transform() error { return r.TransformWithContext(context.Background()) }

// TransformWithContext transforms under ctx.
func (r adapter) TransformWithContext(ctx context.Context) error { return query(ctx, "t") }

var _ Transformer = adapter{}

// Not reported: most of run's callers have no context to pass, so deleting
// it would move context.Background into each of them.
type tmux struct{}

func (t *tmux) run(args ...string) error { return t.runContext(context.Background(), args...) }

func (t *tmux) runContext(ctx context.Context, args ...string) error { return query(ctx, args[0]) }

func (t *tmux) hasSession(name string) error { return t.run("has-session", name) }
func (t *tmux) kill(name string) error       { return t.run("kill", name) }
func (t *tmux) list() error                  { return t.run("ls") }
func (t *tmux) send(ctx context.Context, k string) error {
	_ = ctx
	return t.run("send", k)
}

// Not reported: CommandContext waits for the command in t.Cleanup, which
// runs after t.Context() is cancelled, as Go's internal/testenv does.
func Command(t testing.TB, name string) *exec.Cmd {
	t.Helper()
	return CommandContext(t, context.Background(), name)
}

// CommandContext runs name under ctx and waits for it at cleanup.
func CommandContext(t testing.TB, ctx context.Context, name string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name)
	t.Cleanup(func() { _ = cmd.Wait() })
	return cmd
}

// A deferred telemetry record in a cobra command must still run after a
// signal cancels the command.
var done = &cobra.Command{
	RunE: func(cmd *cobra.Command, args []string) (retErr error) {
		defer func() { record(context.Background(), retErr) }() // want `background-cobra: context.Background inside a cobra command, in deferred cleanup, which must run even once the work is cancelled: use context.WithoutCancel\(cmd.Context\(\)\)`
		return nil
	},
}

func record(ctx context.Context, err error) { _, _ = ctx, err }

// The ctx in scope is itself a root made from nothing: the command's
// context is the one to use, not it.
var check = &cobra.Command{
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := context.WithCancel(context.Background()) // want `background-cobra: context.Background inside a cobra command: use cmd.Context\(\)`
		_ = query(ctx, "put")
		cancel()
		ctx, cancel = context.WithCancel(context.Background()) // want `background-cobra: context.Background inside a cobra command: use cmd.Context\(\)`
		defer cancel()
		return query(ctx, "delete")
	},
}

var _, _, _, _ = orBackground, cleanupKey, elseArm, react
var _, _, _, _ = later, handleStop, withTx, (*proxy).activationLocked
var _, _, _, _ = (*proxy).watch, (*proxy).watchKey, (*activation).restart, perCall
var _, _, _, _ = newDispatcher, (*javascript).parse, fire, install
var _, _, _, _ = (*tmux).hasSession, (*tmux).kill, (*tmux).list, (*tmux).send
var _, _, _ = Command, done, check
