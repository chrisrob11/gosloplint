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
    `*http.Request`, whose `r.Context()` is the one to use. A local that is
    itself a root made from nothing (`ctx, cancel :=
    context.WithCancel(context.Background())`) does not count: the fix
    goes past it, to the command's, test's or caller's context. Nor does one
    whose cancel func has just been called, or a `var ctx` nothing has set,
    or a request the function built itself (`http.NewRequest`,
    `http.ReadRequest`, `httptest.NewRequest`), whose context is
    `context.Background()` too.
    The message depends on what the code shows:
    - the work must not end with `ctx`: it is in a closure the function
      returns, a goroutine, a callback it hands on, a value it returns or
      keeps (an `exec.Cmd`, a stream) and does not close itself, deferred
      cleanup, a call that stops, rolls back, unlocks or releases something,
      the branch of `err != nil`, after `<-ctx.Done()`, or beside a `select`
      that already has a case for it. It says to use
      `context.WithoutCancel(ctx)`, since `ctx` itself would cut the work
      short;
    - the function returns the error of every call the context goes to: it
      says to pass `ctx`, as a cancelled call then reaches the caller;
    - neither: it says what decides (should the work stop when the caller
      gives up?) and that `context.WithoutCancel(ctx)` is the safe choice.

    In a callback that is given a context of its own, the message names
    that parameter. For a `*gin.Context` it names `c.Request.Context()`, as
    gin reuses `c` for the next request;
  - `background-nil-fallback` where a context parameter is nil: in the
    body of `if ctx == nil`, in the else of `if ctx != nil`, or a default
    the next `if ctx != nil { v = ... }` replaces, or the `return` after
    `if ctx != nil { return ctx }`. Passing `ctx` there would pass nil;
  - `background-wrapper` for a function `F` whose body only calls
    `FContext` (or `FCtx`, `FWithContext`) with it, unless `F`'s doc has a
    `Deprecated:` paragraph;
  - `background-cobra` in a function with a `*cobra.Command` parameter,
    pointing to `context.WithoutCancel(cmd.Context())` for deferred
    cleanup and telemetry. `cmd.Context()` alone changes nothing under a
    plain `Execute`; the message ties the signal handling that would make
    Ctrl-C cancel it to every long-running command watching its context;
  - `background-test` in a function with a `testing.TB`, `*testing.T`,
    `*testing.B` or `*testing.F` parameter (a helper in a testutil package).
    Below Go 1.24, which has no `t.Context()`, it names
    `context.WithCancel` with `t.Cleanup(cancel)`;
  - `background-init` in `init`;
  - `background-global` in a package-level variable;
  - `background` otherwise. It says to take `ctx` as the first parameter
    only where the signature is free, and to derive
    `context.WithoutCancel(ctx)` from it where the work must not end with
    the caller's context, as above (a goroutine, cleanup), or where a
    caller runs the function deferred, or once a context has ended (in a
    `case <-ctx.Done()`), which the message names. `ctx` itself is offered
    only where the function returns the error of every call the context
    goes to (a bare `return` of a named result counts). Otherwise a cancel would pass for an answer (a false, an empty
    list, a cached failure), so the message offers
    `context.WithoutCancel(ctx)` and says to return that error first. Where
    a file this build leaves out (`_windows.go`, a build tag) declares or
    calls the function, or a type assertion tests for an interface that
    lists it, the message names that file or interface: no compile error of
    this build would. Where an
    interface of another module sets the method's signature
    (`io.Writer`'s `Write`, or an unexported interface the type is passed
    as), the function is handed on as a func value
    (not a test seam, `var probe = probeTCP`, whose type follows the
    function's), or every caller is such a function, it says to bound the
    call or to run it under a context its owner keeps. Where the package only
    starts the function with `go`, it says to pass the context of the server
    or component that ends the goroutine, never a request's own. Where
    nothing in the package calls it, it says to delete it if nothing else in
    the module does. A function that only returns `context.Background()`
    is to go, each caller passing the context it has. In a function that
    returns a context, the message never offers `context.WithTimeout`: the
    `defer cancel()` that goes with it would end the context it hands back.
    A context and its cancel func that a function sets in
    package-level variables get the message of `background-global`;
- each use of a package-level variable initialised by one of them:
  `background-global`;
- `struct-field`: a struct field of type `context.Context`, named, of an
  exported type, that the package fills with a context made from
  nothing (`context.TODO()`, `context.Background()`, a package-level
  variable holding one), in a struct literal or an assignment: a
  long-lived value whose methods run under a context no caller can cancel.
  In a package other modules can import, the message keeps the exported
  functions' signatures and adds a variant that takes `ctx`;
- `basic-key`: `context.WithValue` and `ctx.Value` with a key of a built-in
  or unnamed type; a key declared as a package-level constant or variable is
  reported once, at its declaration (or at its first use when another
  package declares it), not at every use;
- `ctx.Value` outside an accessor: `value-outside-accessor`;
- `context.WithValue` outside a setter: `withvalue-outside-setter`;
- `exported-key`: in an accessor or a setter, a key of an exported type
  declared in the package, reported once per type, at its declaration.

A read outside an accessor, or a write outside a setter, is reported from
the key's second read (or second write) in the package's non-test files, or
when the key is declared in another file or package.

An accessor is a function declaration of at most 8 statements with a
result, or whose whole body is one statement
(`if f, ok := ctx.Value(k).(F); ok { f() }`), or a function literal of at
most 8 statements with a result, bound to a local name. A setter is a
function declaration of at most 8 statements whose results include a
`context.Context` (or a type implementing it) or an `*http.Request`. A
function of any length that does nothing but read and write one key's value
(a table of variables kept in the context) is the key's accessor too. Where
the package already has an accessor or a setter for the key, the message
names it. The
accessor for a key of another package of the module belongs beside the
key, for every package to share; for a key of another module, in the
package that reads it.

Not reported, because it is the Go the context package and the standard
library write:

- an accessor reading, or a setter writing, a key of an unexported named
  type (`type userKey struct{}`), or of another package's type: the
  `NewContext`/`FromContext` pair the context package documents;
- a struct holding a caller's context: one built per call, request or
  connection with the caller's `ctx`, a queued work item carrying its
  submitter's, a component whose `Start(ctx)` sets its lifetime. Only a
  context made from nothing, in an exported type, is reported;
- a struct that also holds a `context.CancelFunc`, a
  `context.CancelCauseFunc`, or a func field whose name holds "cancel": it
  owns the context's lifetime;
- a struct embedding a `context.Context`: a context type of its own
  (`caddy.Context`), deriving from the context it wraps;
- an options or config struct (a name ending in `Options`, `Opts`,
  `Config`, `Settings`, `Params` and the like): the caller chooses its
  context;
- a struct the package uses as a channel's element, directly or through a
  pointer: a work item carries its context with it, as `http.Request` does;
- a nil fallback for a context that is nil by design: a field of an
  options or config struct left unset (`if opts.Ctx == nil`), or a
  context another module's API hands out nil (logrus's `Entry.Context`,
  cobra's `Command.Context()` when `RunE` runs without `Execute`),
  directly or through the local it is copied to;
- a nil fallback for a struct field or a package-level variable
  (`if c.ctx == nil`, `parent := server.ctx`), and a lazy init that roots
  the type's own lifetime there (`cr.ctx, cr.cancel =
  context.WithCancel(context.Background())`): the nil is the type's unset
  state, not a caller's mistake, and dropping the fallback would pass nil
  where it is unset;
- a context rooted in `context.Background()` whose cancel func the function
  stores in a field or a struct literal, or hands with the context to one
  call (`s.installPTY(ctx, cancel, ...)`): a value owns the lifetime and
  ends it, as a `grpc.ClientConn` does, also when the function has a `ctx`
  for its own dial. With no context in scope, also one whose cancel func it
  keeps in a map or returns. Taking one caller's context would tie a shared
  lifetime to whichever caller came first;
- a function whose signature is set elsewhere (see `background`) when the
  context already ends with the call (a timeout, or a deferred cancel func),
  or when its whole body hands the context to a function of the module, as
  an interface's `Get` beside `getContext` does: there is nothing better to
  write;
- `context.Background()` handed to a `Lock` or `Acquire` whose error the
  function drops and cannot return: the call must wait for the lock, as a
  cancelled context would let the code go on without it;
- `context.Background()` where the command or request that holds the
  context is nil (`if cmd != nil { ctx = cmd.Context() }` after it);
- work that must outlive `ctx` in a module below Go 1.21, which has no
  `context.WithoutCancel`;
- `context.Background()` that only a `sync.Once`, `sync.OnceFunc` or
  `sync.OnceValue` runs, with no context in scope: the result is every
  caller's, and tying it to the first caller's context would keep that
  caller's cancellation for all;
- a timer (`context.WithTimeout(context.Background(), d)`) that a `select`
  waits on beside `ctx.Done()`: the caller's context already ends the wait;
- the one read, or the one write, of a key in the file that declares it: a
  helper for a single call would spread nothing less;
- `context.WithCancel(context.Background())` whose cancel the function
  hands to `context.AfterFunc(ctx, cancel)`: the caller's context is
  already joined for as long as the function wants it (a handshake), and
  the context is detached on purpose after;
- the `context.Background()` that fills a field `struct-field` reports:
  one finding, at the field, says it;
- a `context.Background()` a constructor puts in a field that a method
  later sets from its own `ctx` (`Start(ctx)`): a placeholder until then;
- `context.WithValue` with a key another module declares (an SDK's
  documented auth key): a setter around the one call adds nothing;
- a key typed `any` or another interface: it was forwarded from a caller,
  whose key decides;
- `F` calling `FContext(context.Background(), ...)` when `F` is marked
  `Deprecated:`: the doc already says why the second name stays;
- `F` calling `FContext(context.Background(), ...)` when `F` is a method an
  exported interface, of an imported package or of this one, requires
  (`driver.Conn`'s `Prepare` beside `PrepareContext`): it cannot be
  deleted, and the interface leaves no room for a context;
- `F` calling `FContext(context.Background(), ...)` when most of `F`'s
  calls in the package have no context in scope: `F` is the convenience
  they need, and deleting it would move `context.Background()` into each;
- `context.Background()` handed to a function of the package that
  registers a `t.Cleanup` (Go's `testenv.CommandContext` waits for its
  command there): `t.Context()` is cancelled before cleanups run, so it
  would end what the cleanup waits for;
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
- the last `return` of a function returning a context that its type keeps or
  it derives, for when there is none (`if d.root != nil { return d.root };
  return context.Background()`): the type's own unset state, which no
  parameter would set;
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

Take the context from the caller, as the first parameter, when the
signature is yours to change and the work should stop when the caller gives
up. Change the callers in the same edit, each passing the context it has.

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

Check first what the function does with the error of a cancelled call. If it
returns it, pass `ctx`. If it turns it into an answer, a caller that gives up
would get a wrong one, perhaps cached for everyone else. Take `ctx` for its
values and trace only, or return the error and then pass `ctx`:

```go
// Before
func (c *Client) Installed() bool {
	_, err := run(context.Background(), "jj", "version")
	return err == nil
}

// After: still never cancelled, as before, and now traced.
func (c *Client) Installed(ctx context.Context) bool {
	_, err := run(context.WithoutCancel(ctx), "jj", "version")
	return err == nil
}

// After: or let callers stop it, and tell a cancel from a no.
func (c *Client) Installed(ctx context.Context) (bool, error) {
	_, err := run(ctx, "jj", "version")
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return err == nil, nil
}
```

Work that runs once the context has ended needs a context that has not, with
a limit of its own:

```go
// Before
case <-ctx.Done():
	s.flush() // uses context.Background()

// After
case <-ctx.Done():
	s.flush(ctx)

func (s *Server) flush(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	...
}
```

When the message names a file this build leaves out, change it in the same
edit and check it with that build: `GOOS=windows go vet ./...`.

In a goroutine the work outlives the call, and in a request handler the
caller's context ends as soon as the handler returns. Take `ctx` for its
values and trace, and drop its cancellation:

```go
// Before
func (s *Service) Generate(task Task) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		s.generate(ctx, task)
	}()
}

// After
func (s *Service) Generate(ctx context.Context, task Task) {
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		s.generate(ctx, task)
	}()
}
```

A function the package runs only as a goroutine (`go s.drain()`) needs the
context of whatever ends that goroutine: the server's or the component's. A
request's own ends while the goroutine still runs.

```go
// Before
go copyOutput(proc)

// After: ctx is the server's, which Shutdown cancels.
go copyOutput(s.ctx, proc)
```

A function nothing in the package calls may have no caller at all. Look in the
rest of the module, and delete it if there is none, rather than give it a
parameter nobody passes.

A loop that sleeps between tries must stop when the new `ctx` ends, or it
goes on calling with a cancelled context until its own limit:

```go
// Before
for range 30 {
	if ping(context.Background(), addr) == nil {
		return nil
	}
	time.Sleep(time.Second)
}

// After
for range 30 {
	if ping(ctx, addr) == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
	}
}
```

When something else sets the signature (an interface of another module, a
func type the function is stored as), there is no parameter to add. Bound
the call when its work has a known limit, or run it under a context the type
owns:

```go
// Before
func (c *conn) Write(p []byte) (int, error) {
	return len(p), c.ws.Write(context.Background(), p)
}

// After: made in the constructor, ended by Close.
func newConn(ws *websocket.Conn) *conn {
	c := &conn{ws: ws}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	return c
}

func (c *conn) Write(p []byte) (int, error) { return len(p), c.ws.Write(c.ctx, p) }
func (c *conn) Close() error                { c.cancel(); return c.ws.CloseNow() }
```

A helper that builds a cleanup context also needs a detached one: its callers pass
`t.Context()` or a request's context, which is cancelled before cleanup
runs. Take `ctx` and derive from `context.WithoutCancel(ctx)`:

```go
// Before
func CleanupContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), CleanupTimeout)
}

// After
func CleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), CleanupTimeout)
}
```

### `background-in-scope`

Use the context in hand. For work that must run after the caller is
cancelled (a rollback, an unlock, a detached goroutine, anything on the path
of a failure that may be the cancellation), `context.WithoutCancel` keeps its
values and trace and drops only the cancellation. When you cannot tell which
it is, `context.WithoutCancel(ctx)` is safe: like `context.Background()` it
is never cancelled. Cleanup that could hang also gets a timeout.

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

Work that runs after the call returns gets the same fix, and the message
leads with it: passing `ctx` would cancel the work once the caller's
context ends.

```go
// Before
undo := func() {
	_, _ = c.client.DeleteReaction(context.Background(), req)
}
return undo, nil

// After
undo := func() {
	_, _ = c.client.DeleteReaction(context.WithoutCancel(ctx), req)
}
return undo, nil
```

A callback that is given its own context should derive from that one: the
call that set the callback up has likely returned, and its `ctx` is done,
when it runs. The callback's own may be done too, unless it returns the
error of the call to whoever cancelled it, so detach it.

```go
// Before
cb := func(_ context.Context, result *ToolResult) {
	pubCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	...
}

// After
cb := func(ctx context.Context, result *ToolResult) {
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	...
}
```

When the `ctx` in scope is a root the function made itself, the message
points past it, to the command's or caller's context:

```go
// Before
ctx, cancel := context.WithCancel(context.Background())

// After
ctx, cancel := context.WithCancel(cmd.Context())
```

### `background-nil-fallback`

The context package says never to pass a nil
`Context`. Fix the callers first, tests included: one with nothing better
passes `context.TODO()` itself, where it can be seen. Then drop the
fallback. In the other order a caller that still passes nil panics.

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

The same holds for a helper whose whole job is the fallback
(`func OrBackground(ctx) context.Context`): delete it, and let a caller
with nothing better write `context.Background()` where it can be seen.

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

`cmd.Context()` is the context the root command was run with. Under a plain
`Execute` that is `context.Background()`, so using it changes nothing else
and is safe on its own.

To have Ctrl-C cancel it, run the root with `ExecuteContext` and the context
of `signal.NotifyContext`. That is a separate change to the whole program:
`NotifyContext` keeps Ctrl-C from ending the process by itself, so make it
only once every long-running command stops when its context ends. One that
does not could then only be killed.

`cmd.Context()` is nil until the root command is executed, so a test that
calls the function directly must pass a command it gave a context
(`cmd := &cobra.Command{}; cmd.SetContext(t.Context())`), never a nil
command.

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

Deferred cleanup or telemetry must still run after Ctrl-C cancels the
command, so it detaches from the cancellation and keeps the values:

```go
// Before
defer func() { telemetry.RecordDone(context.Background(), status, retErr) }()

// After
defer func() { telemetry.RecordDone(context.WithoutCancel(cmd.Context()), status, retErr) }()
```

### `background-test`

`t.Context()` (Go 1.24) is cancelled when the test
ends, so a hung migration or server stops with it. The message says "in a
test" for a test or subtest body and "in a test helper" for a helper.
Inside `t.Cleanup` keep `context.Background()`: the test's context is
already cancelled there. A helper that a Cleanup function calls derives from
`context.WithoutCancel(t.Context())` for the same reason. In a module below
Go 1.24, make the context with `context.WithCancel(context.Background())` and
end it with `t.Cleanup(cancel)`.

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

When a function replaces the pair while the process runs (a context switch
that cancels what is under way and starts afresh), make it a method of that
struct, made in its constructor: it ends the old context and stores the new
one under the struct's lock.

### `struct-field`

Pass the context to each method that needs it, as the context package
asks, and delete the field. A struct that starts work and stops it later
keeps the cancel func beside the context, which this check accepts.

```go
// Before
type PriorityQueue struct {
	client *v3.Client
	ctx    context.Context
	key    string
}

func NewPriorityQueue(client *v3.Client, key string) *PriorityQueue {
	return &PriorityQueue{client, context.TODO(), key + "/"}
}

func (q *PriorityQueue) Dequeue() (string, error) { return q.dequeue(q.ctx) }

// After
type PriorityQueue struct {
	client *v3.Client
	key    string
}

func (q *PriorityQueue) Dequeue(ctx context.Context) (string, error) { return q.dequeue(ctx) }
```

Pass `ctx` on to everything in the method that waits. A helper that makes its
own context still waits when the caller's has ended; the message names those it
finds:

```go
// Before
func waitDeleted(c *v3.Client, key string) error {
	ctx, cancel := context.WithCancel(context.Background())

// After
func waitDeleted(ctx context.Context, c *v3.Client, key string) error {
	ctx, cancel := context.WithCancel(ctx)
```

A method that could not be cancelled now can be, halfway. Undo what it has done
by then that others wait on, under a context that has not ended:

```go
// Lock puts its key in the queue, then waits for the keys before it.
func (m *Mutex) Lock(ctx context.Context) error {
	if err := m.enqueue(ctx); err != nil {
		return err
	}
	if err := m.waitForTurn(ctx); err != nil {
		// Left behind, the key would block every later Lock.
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return errors.Join(err, m.dequeue(undo))
	}
	return nil
}
```

In a package that code outside the module can import, a new parameter breaks
its callers. Keep each exported signature, add a variant that takes `ctx`, and
mark the old one `Deprecated:`:

```go
// DequeueContext removes the first item, waiting until ctx ends.
func (q *PriorityQueue) DequeueContext(ctx context.Context) (string, error) { return q.dequeue(ctx) }

// Dequeue removes the first item, waiting until there is one.
//
// Deprecated: use DequeueContext.
func (q *PriorityQueue) Dequeue() (string, error) { return q.DequeueContext(context.Background()) }
```

### `basic-key`

A key of a built-in type collides with any other package's
key of the same type and value (staticcheck's SA1029). The finding sits on
the key's declaration, once, since that is where the fix goes. Declare an
unexported key type, and change every `WithValue` and `Value` of it in the
same edit: a read by the old type finds nothing the new one wrote, and the
compiler does not say so.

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
embedders do not need the raw string. When the package only reads the key, or
only writes it, the other half is somewhere else, and may use the raw string:
read the new key first and fall back to the raw one until every writer is
known to have moved.

```go
// After: callers that still set "scene" are read as before.
func sceneFrom(ctx context.Context) string {
	if s, ok := ctx.Value(sceneKey{}).(string); ok {
		return s
	}
	s, _ := ctx.Value("scene").(string)
	return s
}
```

### `value-outside-accessor` and `withvalue-outside-setter`

Put the key, the type assertion and the value's type in one place, beside
the key, and call that. A value a function needs to do its job is a
parameter, not a context value. For a key another package of the module
declares and many packages read (`caddy.ReplacerCtxKey`), add the one
accessor beside the key, not one per package.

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

Give other packages an exported setter and accessor where they lack one and
move their uses to them, then unexport the key type, so the two are the only
way in and out. The finding sits on the type's declaration, once, however many
accessors and setters use it. In a package that code outside the module can
import, unexporting the type breaks whoever uses it: mark it `Deprecated:`,
pointing at the setter and accessor, and unexport it only when you know
nobody does.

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
- a nil fallback is exported API that callers in other modules still call
  with a nil context, and its doc says so (name the callers, and plan the
  change that makes them pass one).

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
