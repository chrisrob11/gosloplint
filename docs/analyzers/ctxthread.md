# ctxthread

Reports where code does not thread its `context.Context` from the caller. A
context carries the caller's deadline, cancellation and trace; code that
makes its own drops all three without a visible sign, and code that hides one
in a struct or a global, or passes values through it, hides the data flow
from the call site.

Reported, each under the check (the finding's category, the word after
`ctxthread:`) whose fix fits it:

- a call to `context.Background` or `context.TODO`:
  - `background-in-scope` when a context is already in scope: a parameter
    or local variable of the function or of one enclosing a closure, or an
    `*http.Request`, whose `r.Context()` is the one to use;
  - `background-nil-fallback` for `if ctx == nil { ctx = context.Background() }`;
  - `background-wrapper` for a function `F` whose body only calls
    `FContext` (or `FCtx`, `FWithContext`) with it, unless `F`'s doc has a
    `Deprecated:` paragraph;
  - `background-cobra` in a function with a `*cobra.Command` parameter;
  - `background-test` in a function with a `testing.TB`, `*testing.T`,
    `*testing.B` or `*testing.F` parameter (a helper in a testutil package);
  - `background-init` in `init`;
  - `background-global` in a package-level variable;
  - `background` otherwise;
- each use of a package-level variable initialised by one of them:
  `background-global`;
- a struct field of type `context.Context`, named or embedded:
  `struct-field`;
- `basic-key`: `context.WithValue` and `ctx.Value` with a key of a built-in
  or unnamed type; a key declared as a package-level constant or variable is
  reported once, at its declaration (or at its first use when another
  package declares it), not at every use;
- `ctx.Value` outside an accessor: `value-outside-accessor`;
- `context.WithValue` outside a setter: `withvalue-outside-setter`;
- in an accessor or a setter, a key of an exported type declared in the
  package: `exported-key`.

An accessor is a function declaration of at most 8 statements with a
result; a setter is one whose results include a `context.Context` (or a
type implementing it) or an `*http.Request`. Inside a function literal
neither applies.

Not reported, because it is the Go the context package and the standard
library write:

- an accessor reading, or a setter writing, a key of an unexported named
  type (`type userKey struct{}`), or of another package's type: the
  `NewContext`/`FromContext` pair the context package documents;
- a struct that also holds a `context.CancelFunc`, a
  `context.CancelCauseFunc`, or a func field whose name holds "cancel": it
  owns the context's lifetime;
- a struct the package uses as a channel's element, directly or through a
  pointer: a work item carries its context with it, as `http.Request` does;
- a key typed `any` or another interface: it was forwarded from a caller,
  whose key decides;
- `F` calling `FContext(context.Background(), ...)` when `F` is marked
  `Deprecated:`: the doc already says why the second name stays;
- `F` calling `FContext(context.Background(), ...)` when `F` is a method an
  interface from an imported package requires (`driver.Conn`'s `Prepare`
  beside `PrepareContext`): it cannot be deleted, and the interface leaves
  no room for a context;
- `context.Background()` inside a function literal handed to `t.Cleanup`:
  `t.Context()` is cancelled before cleanups run, so a cleanup that must
  still reach a server needs a context of its own;
- `context.WithTimeout(context.Background(), d)` whose context is handed to
  a `Stop`, `Shutdown` or `Close` in the same function: the bounded stop of
  the `net/http` `Server.Shutdown` docs, which must run after the caller's
  context is done;
- a context made only to read its type (inside `reflect.TypeOf`), and a
  package-level `context.Background()` only ever compared (`ctx == noCtx`):
  no work runs under either;
- `init` handing `context.Background()` to a function of its own package
  whose other arguments are nil, constants or empty literals: installing a
  default with nothing configured, which has nothing for a caller to
  cancel;
- a struct field whose context is the type's product (a method returns a
  `context.Context`, as a lease's `Context()` is cancelled when the lease is
  lost); a fluent builder (a method returns its receiver, as
  `Txn(ctx).If(...).Then(...).Commit()` does) that captures the context
  once, as `http.NewRequestWithContext` does; and a type implementing an
  interface from an imported package whose methods cannot take a context,
  when one of those methods reads the stored context, directly or through
  another method (an `io.Writer` forwarding under the context it was built
  with).

`_test.go` files, package `main` and generated files are skipped: those are
where a context legitimately starts. The context package is matched by its
resolved import, so an aliased import is still caught, and `Value` is matched
on the `context.Context` method, so an unrelated `Value` method is not.

## How to fix

### `background`

Take the context from the caller, as the first parameter.

```go
// Before
func runGitOutput(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	return run(ctx, dir, args...)
}

// After
func runGitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	return run(ctx, dir, args...)
}
```

### `background-in-scope`

Use the context in hand. For cleanup that must run
after the caller is cancelled (a rollback, an unlock, a detached
goroutine), `context.WithoutCancel` keeps its values and trace and drops
only the cancellation.

```go
// Before
tx, err := s.pool.Begin(ctx)
if err != nil {
	return err
}
defer tx.Rollback(context.Background())

// After
defer tx.Rollback(context.WithoutCancel(ctx))
```

### `background-nil-fallback`

The context package says never to pass a nil
`Context`. Drop the fallback; a caller with nothing better passes
`context.Background()` itself, where it can be seen.

```go
// Before
func withKeychainLocked(ctx context.Context, op func() error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	...
}

// After
func withKeychainLocked(ctx context.Context, op func() error) error {
	...
}
```

### `background-wrapper`

One function, not two. Have callers pass their
context to the `Context` variant and delete the other; if it is exported
API that must stay, mark it deprecated, as `database/sql` would if it
started today.

```go
// Before
func (d *DB) InsertLog(level, tag, text string) (int64, error) {
	return d.InsertLogContext(context.Background(), level, tag, text)
}

// After: callers call d.InsertLogContext(ctx, ...), or
//
// Deprecated: use InsertLogContext.
func (d *DB) InsertLog(level, tag, text string) (int64, error) {
	return d.InsertLogContext(context.Background(), level, tag, text)
}
```

### `background-cobra`

`cmd.Context()` is the context the root command was
run with. Run the root with `ExecuteContext(signal.NotifyContext(...))` and
Ctrl-C cancels every command's work.

```go
// Before
RunE: func(cmd *cobra.Command, args []string) error {
	return client.Sync(context.Background(), args[0])
},

// After
RunE: func(cmd *cobra.Command, args []string) error {
	return client.Sync(cmd.Context(), args[0])
},
```

### `background-test`

`t.Context()` (Go 1.24) is cancelled when the test
ends, so a hung migration or server stops with it. The message says "in a
test" for a test or subtest body and "in a test helper" for a helper.
Inside `t.Cleanup` keep `context.Background()`: the test's context is
already cancelled there.

```go
// Before
func NewIsolatedDB(t testing.TB) *DB {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	...
}

// After
func NewIsolatedDB(t testing.TB) *DB {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	...
}
```

### `background-init`

`init` runs on import, with no caller to bound or
cancel what it starts. Move the work to a function that takes a context,
called from `main` or a constructor.

```go
// Before
func init() {
	go warmCache(context.Background(), cacheURL)
}

// After: main calls cache.Warm(ctx, cfg.CacheURL) after parsing its config.
```

An `init` that makes a cancellable root for package state
(`opCtx, opCancel = context.WithCancel(context.Background())`) gets the fix
of `background-global` below: own the lifetime in a struct.

### `background-global`

A context made at import outlives every caller.
Delete the variable and take the context as a parameter where it is used.

A package-level context with its cancel func is a process-lifetime root
that any code can end and no caller owns. Own the lifetime in a server
struct instead: keep the context and cancel func as its fields, set by
`Start(ctx)` from the context `main` passes, and ended by `Stop`.

```go
// Before
var backendCtx, endBackend = context.WithCancel(context.Background())

// After
type Backend struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (b *Backend) Start(ctx context.Context) { b.ctx, b.cancel = context.WithCancel(ctx) }
func (b *Backend) Stop()                    { b.cancel() }
```

### `struct-field`

Pass the context to each method that needs it, as the
context package asks. A struct that starts work and stops it later keeps
the cancel func beside the context, which this check accepts.

```go
// Before
type Executor struct {
	ctx   context.Context
	tabID string
}

func (e *Executor) Click(x, y float64) error { return e.b.Click(e.ctx, e.tabID, x, y) }

// After
type Executor struct{ tabID string }

func (e *Executor) Click(ctx context.Context, x, y float64) error { return e.b.Click(ctx, e.tabID, x, y) }
```

### `basic-key`

A key of a built-in type collides with any other package's
key of the same type and value (staticcheck's SA1029). The finding sits on
the key's declaration, once, since that is where the fix goes. Declare an
unexported key type.

```go
// Before
const tenantKey = "tenant"
ctx = context.WithValue(ctx, tenantKey, id)

// After
type tenantKey struct{}
ctx = context.WithValue(ctx, tenantKey{}, id)
```

When the code already has a key type (`caddy.CtxKey`, a `ctxKey` in the
package), give the key that type, and every use keeps working:

```go
// Before
const MatcherNameCtxKey = "matcher_name"

// After
const MatcherNameCtxKey caddy.CtxKey = "matcher_name"
```

An exported key other packages set stays exported with a named type, or
becomes unexported behind an exported setter (`WithScene(ctx, s)`), so
embedders do not need the raw string.

### `value-outside-accessor` and `withvalue-outside-setter`

Put the key, the type assertion and the value's type in one place, beside
the key, and call that. A value a function needs to do its job is a parameter, not a context
value.

```go
// Before
func (p *EgressPolicy) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if fn, ok := ctx.Value(resolverKey{}).(ResolverFunc); ok {
		return fn(ctx, host)
	}
	...
}

// After
func WithResolver(ctx context.Context, fn ResolverFunc) context.Context {
	return context.WithValue(ctx, resolverKey{}, fn)
}

func resolverFrom(ctx context.Context) (ResolverFunc, bool) {
	fn, ok := ctx.Value(resolverKey{}).(ResolverFunc)
	return fn, ok
}

func (p *EgressPolicy) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if fn, ok := resolverFrom(ctx); ok {
		return fn(ctx, host)
	}
	...
}
```

Middleware does the same: call the setter rather than `context.WithValue`.

```go
// Before
next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))

// After
next.ServeHTTP(w, r.WithContext(NewContext(r.Context(), u)))
```

### `exported-key`

Unexport the key type, so the accessor and setter are the
only way in and out.

```go
// Before
type QueryOrigin struct{}

// After
type queryOrigin struct{}
```

## When an ignore is right

"False positive" alone is not a reason: each finding names code that has a
better Go shape. An ignore is right when:

- an API you do not control dictates the shape, such as an interface
  method without a context parameter that must call a context-taking
  function (use `//gosloplint:ignore ctxthread:background <the interface>`);
- a key type must stay exported because other modules read it and no
  accessor can be added in time (say which, and plan the accessor);
- a struct is a work item handed between goroutines through a queue other
  than a channel (a mutex-guarded slice), so it carries its context the way
  a channel's element would.

## Another capability

The same rule holds for any value a caller hands down to scope the work it
asks for: a transaction, a session, a tenant handle. Set `-ctxthread.capability`
to its named type and `-ctxthread.openers` to what creates one, and ctxthread
checks that type instead of `context.Context`, reporting in the same files:

- an opener called inside a function that received the capability (a
  parameter of the type or a pointer to it, of the function or of a function
  literal it sits in): a second capability where the one in hand should have
  been used. For a transaction, the inner work commits on its own and escapes
  the caller's;
- any other opener call: a capability created from nothing where one could
  have been received. `-ctxthread.nested-only` turns this off, for a
  capability such as a transaction that many entry points rightly open.

```go
// With -ctxthread.capability=example.com/app/db.Tx
//      -ctxthread.openers=example.com/app/db.DB.Transact -ctxthread.nested-only

func (s *Store) SaveInTx(tx *db.Tx, r Row) error {
	return s.db.Transact(func(inner *db.Tx) error { // reported: tx is in scope
		return inner.Put(r)
	})
}
```

An unnamed or blank capability parameter is not one in hand, so it does not
count. In this mode the context checks (stored in a struct, `WithValue`,
`Value`) do not run. With no `-ctxthread.capability`, ctxthread checks
`context.Context` exactly as above.

Flags (in golangci-lint, the `ctxthread.<flag>` settings):

- `capability` (default empty, meaning `context.Context`): a named type,
  `pkg/path.Type`.
- `openers` (default empty; required with `capability`): comma-separated
  functions and methods that create one, `pkg/path.Func` or
  `pkg/path.Type.Method`.
- `nested-only` (default false): report only an opener called inside a
  function that received the capability.
