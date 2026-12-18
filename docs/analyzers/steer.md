# steer

Reports the design shapes generated code keeps reaching for: a result typed
`any` or an interface that hides a better type, a typed nil returned as an
interface, an interface with one implementation, recursion with no depth
bound, and a second name for one function. Each finding is prefixed with
its check's name, and each message says what to write instead.

Reported:

- `returns-any`: a result of type `any` or `interface{}`, or a slice, array,
  map, channel, pointer, `iter.Seq` or `iter.Seq2` of it, when what the
  function returns shows a better type: every value it returns is one
  concrete type (`*T` when it returns `nil` too), or it returns its own
  `any` parameter unchanged and never inspects it, so a type parameter
  would hand callers back their own type. An interface method returning
  `any` is reported by its type alone: every implementation inherits it.
- `returns-any-shape`: such a result built as a map under constant keys
  (`map[string]any{"id": id, "kind": "user"}`, or a map filled by
  `m["name"] = name`), or a slice of such maps. The keys are a struct's
  fields.
- `returns-any-pairs`: a `[]any` of constant string keys and values,
  slog's `...any` arguments (`[]any{"id", id}`, `append(args, "n", n)`).
- `returns-interface`: an unexported interface (or one of package `main`)
  that has one implementation in its package, none in its test files, and
  a method returning another of the package's or a third-party interface.
  The methods implementing it are not reported, as the interface fixes
  their signatures; it is reported once, at its name.
- `returns-one-concrete`: an interface result, the standard library's
  included, where every `return` returns the same concrete type, so the
  interface hides nothing.
- `sole-implementation`: a `New*` function returning an interface its own
  package declares that exactly one package-level type of that package
  implements. It takes the place of `returns-one-concrete` on that result.
- `typed-nil`: a `return` handing a local variable declared with no value
  (`var e *MyErr`) to an interface result, when no statement on every path
  to it sets the variable. Where the variable is still nil, the interface
  holds a nil pointer and is not nil: the caller's `err != nil` is true.
  The variable is a pointer, or, for an `error` result, any nilable type
  (`type Errs []error`).
- `unguarded-recursion`: a function, or a group of mutually recursive
  functions, in which no name says `depth`. Off by default: it runs only in
  the packages `recursion-packages` names, the ones that walk input a user
  controls.
- `twin-wrapper`: an exported function or method whose whole body is one
  call, or `return` of one, to the unexported function or method named for
  it with the first letter lowercased (`Fail` and `fail`, `ResolveUncached`
  and `resolveUncached`), passing its parameters through unchanged and in
  order.
- `alias`: any other function whose whole body is such a call to another
  function of the same package, or a method's to another method of the same
  receiver.

`returns-any-shape` and `returns-any-pairs` are cases of `returns-any`:
disabling `returns-any` disables them too.

Not reported, because it is idiomatic Go:

- a value the function did not build: a parameter, a field, a map lookup,
  a call's result (returned whole, `return decode(b)`, or not), a type
  assertion, JSON decoded through `&m`, or a map filled under keys known
  only at run time. Its shape is decided elsewhere; a getter or a registry
  lookup returns what it holds;
- an `any` parameter the function type-asserts, or reassigns, before
  returning it: a walk over a decoded JSON tree;
- values of two or more concrete types, as `image.Decode`, `net.Listen` and
  `json.Decoder.Token` return: the interface or `any` is the only type they
  share;
- a `[]any` of one type: it is what a `...any` parameter takes
  (`database/sql`'s arguments, `fmt`'s);
- a slice, array or map of an interface: a `[]*T` does not convert to the
  `[]I` a caller passes on;
- `error`, and every interface with an `Error() string` method, returned as
  `error` is;
- an `any` another package names (`crypto.PublicKey`, `driver.Value`);
- an exported function hiding an unexported type behind an interface with
  other implementations, or another package's (`hash/crc32.New` returns
  `hash.Hash32`);
- a func type adapting a func to an interface (`http.HandlerFunc` returned
  as `http.Handler`);
- a function declared again in a file the build constraints leave out
  (`_windows.go` beside `_unix.go`): it returns another type there;
- an interface method returning an interface (`fs.FS.Open` returns
  `fs.File`), and an exported interface, which other packages may
  implement;
- a signature something else fixes: a method an interface names, this
  package's or one it can see through its imports (`heap.Interface.Pop()
  any`), or `MarshalYAML`; a function used as a value (passed as a
  callback, stored in a field); a func literal passed, stored, returned, or
  assigned to a variable that is itself passed on; a func-typed field,
  parameter or type, whose functions are read where they are declared.

`sole-implementation` does not count a test fake as a second
implementation, and does count a type declared in a file the build
constraints leave out that has the interface's methods by name.

Both forwarder checks need the two signatures identical (`types.Identical`,
parameter names aside, the callee's as the call instantiates it, so a
generic `IsBlocked[T ~int64]` called with a `UserID` counts) and every
argument to be the parameter in its position, the variadic one spread: a
conversion, a constant, a reordering, or a call's results passed as the
arguments is an adapter, not a second name. Not reported:

- a call into another package (`binary.AppendVarint`), including through a
  dot import, or through a func-typed variable or field;
- a method calling a package function, a field's method (`c.w.flush(err)`),
  another value's, a method promoted from an embedded field, or a method
  expression;
- a method with the name and signature of a method of a named interface the
  package can see (its own and its imports', transitively): the interface
  needs the method to exist. A generic interface's method matches on name
  and number of parameters and results. Whether the receiver implements it
  is not checked;
- either function used as a value in the package's non-test files (passed,
  stored in a field or variable, a method value): it may be needed for its
  identity;
- either function named by a `//go:linkname` directive or marked
  `//go:noinline`, a wrapper whose doc has a `Deprecated:` paragraph (kept
  for its callers), and a callee that is recursive or has no body
  (implemented in assembly);
- a callee in a file with a `//go:build` line, or declared again in a file
  the build constraints leave out (`_linux.go` beside `_darwin.go`): the
  wrapper is the portable name;
- test files: an `export_test.go` hands an unexported function to the
  external tests under an exported name, and a test helper may rename for
  readability.

A doc comment does not exempt a forwarder.

## How to fix

### `returns-any`

`returns-any`, one concrete type: return it. Every caller drops its type
assertion, and the compiler checks what it does with the value.

```go
// Before
func (s *Server) WebTransportServer() any { return s.wt }

// After
func (s *Server) WebTransportServer() *webtransport.Server { return s.wt }
```

`returns-any`, nil or one type: return a pointer, `nil` for none.
`database/sql` sends a nil pointer as `NULL`, and `encoding/json` writes
`null`, so a helper that existed only to produce an untyped `nil` goes away.

```go
// Before
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// After: callers pass a *string, nil for none.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
```

`returns-any`, the parameter handed back: make the function generic, so a
caller gets back the type it passed instead of asserting it.

```go
// Before
func (p *Pool) LoadOrStore(key, value any) (any, bool)

// After
func (p *Pool[T]) LoadOrStore(key string, value T) (T, bool)
```

`returns-any`, an interface method: give the method a concrete result, or
make the interface generic over it. Its implementations follow.

```go
// Before
type Executor interface{ Execute(ctx context.Context, t Task) (any, error) }

// After
type Executor interface{ Execute(ctx context.Context, t Task) (Result, error) }
```

### `returns-any-shape`

Declare the struct the keys describe, with json tags
(`omitempty` for a key set only sometimes), and return it. Callers and the
compiler see its fields; a typo in a key becomes a build error.

```go
// Before
func buildFileSignBody(path string, expiresIn int) map[string]any {
	body := map[string]any{"path": path}
	if expiresIn > 0 {
		body["expires_in"] = expiresIn
	}
	return body
}

// After
type fileSignBody struct {
	Path      string `json:"path"`
	ExpiresIn int    `json:"expires_in,omitempty"`
}

func buildFileSignBody(path string, expiresIn int) fileSignBody {
	return fileSignBody{Path: path, ExpiresIn: expiresIn}
}
```

### `returns-any-pairs`

One misaligned pair in a `[]any` logs `!BADKEY` at run
time, and only on the path that builds it. Return `[]slog.Attr` and log with
`LogAttrs`, so the compiler checks each pair.

```go
// Before
func auditAttrs(r *http.Request, event string) []any {
	return []any{"event", event, "method", r.Method, "path", r.URL.Path}
}
logger.Info("auth", auditAttrs(r, "login")...)

// After
func auditAttrs(r *http.Request, event string) []slog.Attr {
	return []slog.Attr{slog.String("event", event), slog.String("method", r.Method), slog.String("path", r.URL.Path)}
}
logger.LogAttrs(ctx, slog.LevelInfo, "auth", auditAttrs(r, "login")...)
```

### `returns-interface`

Drop the interface, have its constructor return the
struct, and let each caller that needs an abstraction declare the
interface it needs where it accepts one. Its methods may then return their
concrete types too.

```go
// Before
type mcpClient interface {
	Tools(ctx context.Context) (toolSet, error)
	Close() error
}

func connect(ctx context.Context, url string) (mcpClient, error) { ... return &taskMCPClient{...}, nil }

// After
func connect(ctx context.Context, url string) (*taskMCPClient, error) { ... }
```

### `returns-one-concrete`

Return the concrete type. A caller that needs the
interface (to accept several implementations, or a fake in a test) declares
it where it accepts one, and `*T` satisfies it there.

```go
// Before
func newRedisRateLimiter(c *redis.Client, window time.Duration) SlidingWindowRateLimiter {
	return &redisRateLimiter{client: c, window: window}
}

// After
func newRedisRateLimiter(c *redis.Client, window time.Duration) *redisRateLimiter {
	return &redisRateLimiter{client: c, window: window}
}
```

### `sole-implementation`

Return the struct from the constructor, and declare
the interface where a caller accepts it, once there is a second
implementation.

```go
// Before
type AuditLogger interface{ Log(ctx context.Context, e Event) error }

func NewAuditLogger(q *db.Queries) AuditLogger { return &dbAuditLogger{q: q} }

// After
func NewAuditLogger(q *db.Queries) *DBAuditLogger { return &DBAuditLogger{q: q} }
```

### `typed-nil`

Return `nil` explicitly on the path where nothing was set, or
declare the variable with the interface's type, so its zero value is a nil
interface.

```go
// Before
func collect(in []error) error {
	var out Errs
	for _, err := range in {
		if err != nil {
			out = append(out, err)
		}
	}
	return out // never nil as an error, even when in held no error
}

// After
func collect(in []error) error {
	var out Errs
	for _, err := range in {
		if err != nil {
			out = append(out, err)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
```

### `unguarded-recursion`

`unguarded-recursion` (with `recursion-packages` set): deep enough input
overflows the stack, which is fatal and cannot be recovered. Bound the depth
and refuse past it.

```go
// Before
func eval(e Expr) Value { /* ... */ return eval(e.Left) }

// After
func eval(e Expr, depth int) (Value, error) {
	if depth > maxDepth {
		return nil, errTooDeep
	}
	// ...
}
```

### `twin-wrapper`

Export the one function and delete the wrapper.

```go
// Before
func ResolveUncached(name string) (Addr, error) { return resolveUncached(name) }

func resolveUncached(name string) (Addr, error) { ... }

// After
func ResolveUncached(name string) (Addr, error) { ... }
```

### `alias`

Call the original and delete the second name; two names for one
function are two things to keep in step.

```go
// Before
func IsBlockedUser(id UserID) bool { return IsBlocked(id) }

// After: callers call IsBlocked(id).
```

## When an ignore is right

"False positive" alone is not a reason: each finding names code that has a
better Go shape. An ignore is right when:

- an API you do not control dictates the signature, and steer cannot see
  it: a method an interface in a package that imports this one names, or a
  function registered by reflection or code generation (say which API, as
  `//gosloplint:ignore steer:returns-any the plugin loader calls Snapshot by name`);
- an exported function's result type is published API that cannot change
  in this release (say when it can);
- `typed-nil` on a variable some statement does set on every path in a way
  steer does not follow (through a closure, a `goto`), when restructuring
  the function would make it harder to read.

Scope: each check reads one package through its type information. The
interfaces a method may implement are those of the package and everything it
imports; an interface declared in a package that imports this one is not
seen. `returns-interface` reads the package's `_test.go` files in its
directory for fakes, by their methods' names or an embedded interface. The
recursion call graph is the package's static calls, plus, for a call
through an interface method, every method of that name whose receiver
implements the interface. Generated files are skipped.

Flags:

- `-steer.disable` (default empty): comma-separated checks not to run;
  `returns-any` takes `returns-any-shape` and `returns-any-pairs` with it.
- `-steer.recursion-packages` (default empty): comma-separated import path
  patterns in which `unguarded-recursion` runs; `...` matches any string, so
  `...` is every package and `example.com/app/parse/...` a subtree.

In golangci-lint they are the `steer.disable` and `steer.recursion-packages`
settings.
