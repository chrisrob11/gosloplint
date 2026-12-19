//go:build !windows

package a

import (
	"context"
	"database/sql"
	"log"
	"os/exec"
	"time"

	"github.com/sirupsen/logrus"
)

// From magpie: the function has a twin in the files of another platform,
// which the local build does not compile.
func saveCredential(url string) error {
	return query(context.Background(), url) // want `background: .* add ctx as the first parameter of saveCredential, pass it here, .*\. ripple_windows.go, which this build leaves out, uses or declares saveCredential too: change it in the same edit, as only that build would fail`
}

type backend struct {
	ctx    context.Context
	cancel context.CancelFunc
	db     *sql.DB
	done   chan struct{}
}

// Only another platform's file calls it.
func (b *backend) poll(name string) {
	_ = query(context.Background(), name) // want `background: .*\. ripple_windows.go, which this build leaves out, uses or declares poll too`
}

// From picoclaw: Start replaces the context, so the constructor's is a
// value to hold until then. Not reported.
func newBackend(db *sql.DB) *backend {
	return &backend{ctx: context.Background(), db: db, done: make(chan struct{})}
}

func (b *backend) start(ctx context.Context) {
	b.ctx, b.cancel = context.WithCancel(ctx)
	go func() {
		defer close(b.done)
		for {
			select {
			case <-time.After(time.Second):
				b.flush()
			case <-b.ctx.Done():
				b.flush()
				return
			}
		}
	}()
}

// From artex: the last flush runs once the server's context has ended, so
// that context would lose what it saves.
func (b *backend) flush() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // want `background: context.Background creates a context from nothing, and the call at ripple.go:\d+ runs deferred or once a context has ended: add ctx as the first parameter of flush and use context.WithoutCancel\(ctx\), which keeps its values and trace but not its cancellation\. Do not use ctx itself here`
	defer cancel()
	if err := query(ctx, "save"); err != nil {
		log.Print(err)
	}
	b.record()
}

// One call further down the same path, and unbounded.
func (b *backend) record() {
	_ = query(context.Background(), "record") // want `background: .*, and the call at ripple.go:\d+ runs deferred or once a context has ended: add ctx as the first parameter of record and use context.WithoutCancel\(ctx\) under a context.WithTimeout`
}

// What a deferred call is given is worked out at once.
func (b *backend) report(name string) {
	defer log.Print(b.size(name))
}

func (b *backend) size(name string) error {
	return query(context.Background(), name) // want `background: .* add ctx as the first parameter of size, pass it here`
}

// From tuios: the failure is kept as an answer, so a caller's cancel would
// be kept too.
func (b *backend) ready(name string) bool {
	return query(context.Background(), name) == nil // want `background: .* add ctx as the first parameter of ready, have each caller pass the one it has, and use context.WithoutCancel\(ctx\) here, which like context.Background is never cancelled but keeps the caller's values and trace\. ready does not return the error of a cancelled call, so a cancel of ctx itself would pass for a real answer: to let callers stop this work, return that error first`
}

// The error comes from what the call returns: a row's Scan, a command's Run.
func (b *backend) count() (int, error) {
	var n int
	if err := b.db.QueryRowContext(context.Background(), "select count(*)").Scan(&n); err != nil { // want `background: .* add ctx as the first parameter of count, pass it here`
		return 0, err
	}
	return n, nil
}

func (b *backend) version() (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", "version") // want `background: .* add ctx as the first parameter of version, pass it here`
	cmd.Dir = "/"
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// From magpie: the error is logged and then returned.
func fetchCatalog() error {
	err := query(context.Background(), "catalog") // want `background: .* add ctx as the first parameter of fetchCatalog, pass it here`
	if err != nil {
		log.Print(err)
	}
	return err
}

type outcome struct{ err error }

// From larkcli: the error is returned in a field of the result.
func installSkill(dir string) *outcome {
	r := &outcome{}
	cmd := exec.CommandContext(context.Background(), "npx", "add") // want `background: .* add ctx as the first parameter of installSkill, pass it here`
	cmd.Dir = dir
	r.err = cmd.Run()
	return r
}

// From pentagi: the function put in the map runs long after the one that
// makes it has returned, so that one's context may have ended.
func doors() map[string]func() error {
	out := map[string]func() error{}
	out["a"] = func() error {
		return query(context.Background(), "a") // want `background: .* in a callback or goroutine that may run after the call returns: .* Do not use ctx itself here`
	}
	return out
}

// From picoclaw: a type assertion to the interface would fail at run time.
type Scoped interface{ Scope(key string) error }

func (b *backend) Scope(key string) error {
	return query(context.Background(), key) // want `background: .*\. Change Scope in Scoped, the interface at ripple.go:\d+ too, or a type assertion to it fails with no compile error`
}

func scopeOf(v any) error {
	if s, ok := v.(interface{ Scope(key string) error }); ok {
		return s.Scope("k")
	}
	return nil
}

// From pentagi: an unexported interface of another module takes the type.
type gormLogger struct{}

func (gormLogger) Print(v ...any) {
	_ = query(context.TODO(), "log") // want `background: context.TODO in Print, whose signature logrus.printer sets, so do not add a ctx parameter`
}

func init() { logrus.SetPrinter(gormLogger{}) }

var _, _, _, _ = saveCredential, newBackend, (*backend).start, (*backend).report
var _, _, _, _ = (*backend).ready, (*backend).count, (*backend).version, scopeOf
var _, _, _ = fetchCatalog, installSkill, doors

// The bare return hands back the error. From artex's DeleteFinding.
func (b *backend) drop(name string) (n int64, err error) {
	err = query(context.Background(), name) // want `background: .* add ctx as the first parameter of drop, pass it here`
	return
}

func (b *backend) dropAll() error {
	_, err := b.drop("all")
	return err
}
