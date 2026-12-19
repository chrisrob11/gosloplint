package a

import "context"

type daemon struct{ root context.Context }

// recovery hands out the daemon's context, or one for a test that never ran
// it: the type's own unset state, which a ctx parameter would not fix, and
// WithTimeout here would hand back a context its own defer has cancelled.
// From multica's Daemon.recoveryContext.
func (d *daemon) recovery() context.Context {
	if d.root != nil {
		return d.root
	}
	return context.Background()
}

func (d *daemon) stop() {
	defer func() { _ = query(d.recovery(), "stop") }()
}

// orTODO's other context is its parameter: the callers pass nil.
func orTODO(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.TODO() // want `background-nil-fallback: context.TODO stands in for a nil ctx: .*, then return ctx alone: while a caller still passes nil, that hands on a nil context$`
}

func useOrTODO() error { return query(orTODO(nil), "x") }

// testCtx is a name for context.Background. From beads' conformance.go.
func testCtx() context.Context {
	return context.Background() // want `background: context.Background creates a context from nothing, and testCtx hands it out: delete testCtx, and have each caller pass the context it has \(t.Context\(\) in a test\), taking ctx as its first parameter where it has none; for work that must finish`
}

func seed() error { return query(testCtx(), "seed") }

// saveCtx's caller runs it deferred, and it cannot bound what it returns.
func saveCtx(id string) context.Context {
	ctx := context.WithValue(context.Background(), keyID{}, id) // want `use context.WithoutCancel\(ctx\), which keeps its values`
	return ctx
}

type keyID struct{}

func saves(id string) {
	defer func() { _ = query(saveCtx(id), "save") }()
}
