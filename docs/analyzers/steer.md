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
  concrete type, or it returns its own `any` parameter unchanged and never
  inspects it, so a type parameter would hand callers back their own type.
  When `nil` comes only beside `false` (`return "", nil, false`), the fix
  named is the value type itself, its zero value beside `false`; an
  exported function hiding an unexported type that way is left alone, as
  callers could not name it. When the concrete type is declared inside the
  function, no signature can name it, so the fix says to move it to package
  level first. An interface method returning `any` is
  reported by what the package's implementations return there: when each
  returns the same one concrete type, the fix named is that type; when
  each returns its own, and no slice, array or map of the package holds
  the interface, a type parameter on it.
- `returns-any-nil`: such a result where every value returned is `nil` or
  one concrete type, when some caller outside the tests type-asserts or
  type-switches the result, directly or through the local it is assigned to:
  `*T`, `nil` for none, removes that assertion. When every value is what a pointer
  parameter points to (`NullInt(i *int)` returning `*i`), the fix named is
  to pass the pointer and delete the function. Not reported otherwise: a
  value that only goes into SQL arguments, a JSON map or a `%v` gains
  nothing from a pointer (`%v` prints its address), and one stored in an
  `any` that is type-switched elsewhere would break (`case string:` no
  longer matches a `*string`). Nor when some call's result lands as one
  value in an `any` whose `nil` its reader sees: an `any` parameter,
  field, variable or result, a local passed on only as one, or one side of
  `==` or `!=` against an `any` (`setOpt(p, key, envPane())` where
  `setOpt` tests `v != nil`). There a nil `*T` would be a non-nil `any`,
  so the untyped `nil` is the point.
- `returns-any-shape`: such a result built as a map under constant keys
  (`map[string]any{"id": id, "kind": "user"}`, or a map filled by
  `m["name"] = name`), or a slice of such maps, outside test files. The
  keys are a struct's fields. The message says what the struct must keep of
  the map, naming each key: one not set on every path to a return (in a
  branch, or after an earlier return) needs a pointer field with
  `omitempty`, and one set to `nil` a pointer without it. Where some path
  returns another function's map whole, its keys count too, and the message
  names that function: it returns the same struct. Where some path returns
  `nil` and no error, the struct goes by pointer. Where the map
  has one key and every call of the unexported builder indexes it at once
  (`logIDFrom(resp)["log_id"]`), the fix named is to return the value itself. A map with an
  `apiVersion` key and a constant `kind` is a Kubernetes object: in a module
  that imports `k8s.io/` packages, the fix named is the kind's typed struct
  from `k8s.io/api`. Not reported when one path sets a key to `nil` and
  another leaves it out, since a reader may tell the null from the missing
  key and no one struct field does; when a value is a func (a table looked
  up by name); when the map is a JSON Schema (`"type": "string"` beside
  `description`, `enum`, `properties`, ...), an open vocabulary; or when the
  result is a declared name for a JSON object (`type object =
  map[string]any`). Nor when some path returns a map whose keys cannot be
  read, decoded or built by a function looked up in a table: a struct of the
  keys that can be read would lose the others. Nor when the map travels as an
  `any`, through arguments, fields and results, to code outside the tests
  that asserts it back (`m, ok := result.(map[string]any)`): a struct fails
  that assertion, in silence where it has an `ok`. Beyond the package, steer
  follows it one step, by name: a field of an exported type
  (`e.Payload.(map[string]any)`) and a parameter of another package of the
  module. Nor when the map is put into a map some other function made, whose
  elements under that key the package asserts to maps, or a caller ranges
  over it. Nor when the map is built by a func literal called where
  it stands, a map literal with conditions; or goes into a slice or map
  beside maps that other code decodes or builds, which the struct's type
  would shut out; or when an `any` result is `nil` on some path and lands in
  an `any`, where a nil pointer is not `nil`. Nor when the map is what an API
  takes: the builder is exported, no code of its package outside the tests
  calls it, and the package's exported API holds that map type (an
  exported field such as `Event.Payload map[string]any`, a parameter of
  another exported function such as `LogFeed(kind string, payload
  map[string]any)`); a call, directly or through the local it is assigned
  to, passes it where that map type is the parameter, or puts it in place
  of a parameter of that type (`node = merged`, in a walker of generic
  maps); a caller keeps it in a local and returns, stores or sends that as
  the same map type; or it reaches a TOML or YAML encoder, a template
  (`{{.title}}`) or a Redis call, where json tags mean nothing and a
  struct's field names become the keys.
- `returns-any-pairs`: a `[]any` of constant string keys and values,
  slog's `...any` arguments (`[]any{"id", id}`, `append(args, "n", n)`).
- `returns-interface`: an unexported interface (or one of package `main`)
  that has one implementation (see below for what counts as another), a
  method returning another of the package's or a third-party interface,
  and no type assertion or type switch case naming it. The methods
  implementing it are not reported, as the interface fixes their
  signatures; it is reported once, at its name.
- `returns-one-concrete`: an interface result, other than the standard
  library's, where every `return` returns the same concrete type, so the
  interface hides nothing. Where one returns `nil` beside an error, the
  message says what that becomes: the zero value of a struct, or a nil
  pointer, which is not nil once passed on as the interface. Not reported
  when a caller in the package returns the result on as the interface with
  the error unread, where that typed nil would be made; when the concrete
  type is a decorator, a struct with one field of the interface
  (`&countingReader{Reader: r}`); when a sibling returns the interface too,
  another function, or method of the same type, whose name of three words
  or more is one word apart (`createToolObservation` and
  `createAgentObservation`, `UserDynamicClient` and
  `UserDynamicClientSnapshot`), since the family answers in one type; or when the function is a switch picking
  an implementation, another case of which refuses its kind
  (`case "bitbucket": return nil, errNotImplemented`).
- `sole-implementation`: a `New*` function returning an interface its own
  package declares that exactly one package-level type implements, with no
  other implementation seen. It takes the place of `returns-one-concrete`
  on that result. When that type is unexported, the fix named is to export
  it and return it, in the interface's place when the interface has its
  exported name. Not reported when the interface is the package's API
  beyond the constructor: an exported function or method of the package
  takes it (`Scheduler.Schedule(j Job)`, so `NewJob` adapts a func to it as
  `http.HandlerFunc` does), or, in a package other modules can import (no
  `internal` element in its path, not `main`), another exported function
  returns it or a field holds it; an exported `...Config`, `...Options`,
  `...Deps` or `...Params` struct has an exported field of it, where a
  caller puts its own; or a method of an interface in another package of the
  module takes or returns it (`UnitOfWork.Remotes() domain.Remotes`), which
  fakes of that interface implement. Its importers program against the interface, and returning the struct breaks
  them. When the interface is exported from a package other modules can
  import, the message adds that a library keeps it: the swap breaks code no
  search of this module shows.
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
  receiver. When the wrapper is exported and the callee is not, the fix
  depends on who uses each: delete the wrapper when no other package of the
  module names it and none outside can import it (an `internal` path or
  `main`); keep whichever of the two names says what it does when other
  functions here call the callee; else rename the callee to the wrapper's
  name. Not reported when
  the callee has more than two other callers in the package, tests
  included: it is the package's own word for the thing, and the export its
  API name.

`returns-any-nil`, `returns-any-shape` and `returns-any-pairs` are cases of
`returns-any`: disabling `returns-any` disables them too.

An interface has another implementation, for `returns-interface`,
`sole-implementation` and `returns-one-concrete`, when steer sees any of:
a type in a file the build constraints leave out with the interface's
methods by name; a test double in the package's own test files (a type
with its methods by name, a struct embedding the interface, or a value set
into a field of the interface's type, as a fake clientset is); another
concrete type the package's code converts to it (returns, passes, assigns
or stores as it, `return mcphttp.New(...)`); and, for an exported
interface, a type in another package of the module, its tests included,
that embeds it (a test decorator) or has its methods by name: in a
package importing this one, or, for an interface of three methods or
more, in any package (a recorder mock built for the interface without
importing it, as etcd's `mockstorage.StorageRecorder` is for `Storage`).

Not reported, because it is idiomatic Go:

- an interface result where a `return` hands back `nil` with no error
  beside it (`return nil`, `return nil, false`): nil for none. A concrete
  pointer result would hand every caller passing it on as the interface a
  typed nil (`http.NewRequest(method, url, o.BodyReader())`). `return nil,
  err` is a failure, not none, and does not count;
- an interface method returning `any` that also takes an `any` (a door
  for templates or reflection, `Param(key any) (any, error)`), one
  returning a `map[string]any` (a document of keys the user writes: front
  matter, options), one with the name and signature of another package's
  interface method (`Sys() any`, as `fs.FileInfo` has), and one whose
  implementations steer cannot read in the package's files, that return
  several types (a string or a number by kind), or that a generic type
  provides (`Typed[T]` erasing its `T` behind the interface): there `any`
  is what the interface means;
- an `any` result whose doc comment says why: it is opaque, callers
  type-assert it to a type the doc names, or it is exposed as `any` (to
  keep a dependency's type out of the package's API);
- a map result some call passes, stores or returns as its own map type (a
  `Params map[string]any` field, a handler registry's `(map[string]any,
  error)`): that slot dictates the map;
- a nil-or-`[]byte` result (or another slice or map) some call hands
  `database/sql`: the untyped `nil` is `NULL`, while a nil slice is up to
  the driver;
- a standard library interface result (`io.ReadCloser`, `http.Handler`,
  `http.RoundTripper`): the currency callers pass on, even when one
  unexported type is behind it;
- a method of the name and signature of a method of an interface the
  package sees (`WidthMethod() uv.WidthMethod` on a type drawn through a
  `uv.Screen`), a function returning two or more results identical to a
  method of the result interface itself (`(tea.Model, tea.Cmd)`, as
  Bubble Tea's `Update` returns, so `Update` returns the helper's call),
  and a function whose call is put into a slice, array or map of its
  interface (one of a family of constructors feeding `[]Commander`);
- a function with parameters whose exact signature two other functions of
  the package share (`newCompletionCase`, `newJSONCase` and `newToolCase`,
  each a `func(definition) (TestCase, error)` a switch or a table picks
  among): builders of one func type must each return the interface they
  share; and a func literal in a package-level variable that the package or
  its tests assign (`var archiveBucket = func() (archiveStore, bool)`,
  replaced by a test with a func returning a fake): a seam, which a
  concrete result would shut out;
- a value the function did not build: a parameter, a field, a map lookup,
  a call's result (returned whole, `return decode(b)`, or not), a type
  assertion, JSON decoded through `&m`, or a map filled under keys known
  only at run time. Its shape is decided elsewhere; a getter or a registry
  lookup returns what it holds;
- an `any` parameter the function type-asserts, or reassigns, before
  returning it: a walk over a decoded JSON tree;
- an `any` result of a function taking an `any`, `[]any` or `...any`
  parameter whose returns steer cannot follow (Hugo's
  `doArithmetic(inputs []any) (value any, err error)`, backing template
  functions whose result is an int64, a float64 or a string by their
  inputs): a door for dynamic values, its result type decided by what it
  is given; and an `any` result of a method declared in a test file on a
  type declared in one (`countMethod.Count() any`), a fixture whose
  signature is what the test exercises, often through reflection;
- a fork of the standard library (a package half of whose files carry the Go
  Authors' copyright, a file that does, or one under a `go_templates`
  directory), which follows upstream;
- for `alias` and `twin-wrapper`, a forwarder whose body holds a comment
  saying why it keeps its own name (Go's `HasGoRun`: "for now, having go run
  and having go build are the same"), two capabilities that may part;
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
  any`), or `MarshalYAML`; a method of a generic interface, in any package
  it can see, whose every method the receiver has with the same number of
  parameters and results, and `any` where the interface says `any`
  (`Mutation[In]`'s `Resolve(ctx, In) (any, error)`); a method of the name and signature of such an
  interface's method on a type with at least half its methods (a stub of a
  wide interface used through a narrower one); a function used as a value
  (passed as a callback, stored in a field); a func literal passed, stored,
  returned, or assigned to a variable that is itself passed on or whose
  call's results a `return` hands back whole (a helper closure inside a
  `tea.Model`'s `Update`); a func-typed field, parameter or type, whose
  functions are read where they are declared.

Both forwarder checks need the two signatures identical (`types.Identical`,
parameter names aside, the callee's as the call instantiates it, so a
generic `IsBlocked[T ~int64]` called with a `UserID` counts) and every
argument to be the parameter in its position, the variadic one spread: a
conversion, a constant, a reordering, or a call's results passed as the
arguments is an adapter, not a second name. Not reported:

- `func init()`: it runs itself and cannot be called instead;
- a member of a family named in parallel, three words or more, whose
  sibling (its name with one word swapped, `NewRedisIPLimiter` beside
  `NewMemoryIPLimiter`) is one call that adapts its arguments: the wrapper
  keeps the family's call sites symmetric. A sibling that only forwards
  too does not count;
- for `alias`, one of several named modes of one function: another function
  is one call of the same callee too, passing its own parameters and a
  constant, `nil` or literal for the rest (`revokeAndRemoveMember` passing
  `revokeMember` a `nil` where `revokeAndDemoteToGuest` passes on its
  projects). The names say which mode a caller asks for;
- a call into another package (`binary.AppendVarint`), including through a
  dot import, or through a func-typed variable or field;
- a method calling a package function, a field's method (`c.w.flush(err)`),
  another value's, a method promoted from an embedded field, or a method
  expression;
- two exported questions of policy, of no parameters and returning one
  `bool`, the wrapper named `Can...`, `May...`, `Should...` or `Needs...`
  (`CanRemoveAll` calling `CanFactoryReset`): they share today's answer, not
  their meaning. An `Is...` or `Has...` asks a fact, and one fact needs one
  name;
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

- a file that is the package's exported surface: four functions or more,
  every one exported and one call of an unexported function or method of the
  package, some with arguments of their own. The file lists what other code
  may use, apart from the code itself.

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

`returns-any`, a type declared inside the function: move it to package
level, then return it.

```go
// Before
func (s *Session) history() any {
	type entry struct{ Role, Text string }
	return []entry{...}
}

// After
type historyEntry struct{ Role, Text string }

func (s *Session) history() []historyEntry
```

`returns-any`, the parameter handed back: make the function generic, so a
caller gets back the type it passed instead of asserting it.

```go
// Before
func (p *Pool) LoadOrStore(key, value any) (any, bool)

// After
func (p *Pool[T]) LoadOrStore(key string, value T) (T, bool)
```

`returns-any`, an interface method whose implementations all return one
type: give the method that result. Its implementations follow.

```go
// Before
type Executor interface{ Execute(ctx context.Context, t Task) (any, error) }

// After
type Executor interface{ Execute(ctx context.Context, t Task) (Result, error) }
```

`returns-any`, `nil` only beside `false`: return the value type, and its
zero value beside `false`. The `ok` already says there is none, so a
pointer would only add a typed nil.

```go
// Before
func (t *Traffic) ftsFilter(term string) (cond string, arg any, ok bool) {
	if len(term) < 3 {
		return "", nil, false
	}
	return "rowid IN (SELECT rowid FROM fts WHERE fts MATCH ?)", quote(term), true
}

// After
func (t *Traffic) ftsFilter(term string) (cond, arg string, ok bool)
```

`returns-any`, an interface method with an implementation per provider:
make the interface generic over the result, so each implementation names
the type it returns and its callers stop asserting it.

```go
// Before
type Runner interface {
	Send(prompt string, conv []any) (any, error)
}

// After
type Runner[R any] interface {
	Send(prompt string, conv []R) (R, error)
}

func (r *AnthropicRunner) Send(prompt string, conv []anthropic.Message) (anthropic.Message, error)
```

### `returns-any-nil`

Return a pointer, `nil` for none, so the caller's type assertion goes
away. Where a caller stores the result in an `any` and later tests it
against `nil`, test the pointer before storing it: a nil `*string` in an
`any` is not `nil`.

```go
// Before
func nullName(s string) any {
	if s == "" {
		return nil
	}
	return s
}
if s, ok := nullName(name).(string); ok {
	greet(s)
}

// After
func nullName(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
if s := nullName(name); s != nil {
	greet(*s)
}
```

`returns-any-nil`, what a pointer parameter points to: the pointer already
says none, and `database/sql` sends a nil one as `NULL`. Pass the pointer
and delete the helper.

```go
// Before
func NullInt(i *int) any {
	if i == nil {
		return nil
	}
	return *i
}
args := []any{issue.Title, NullInt(issue.EstimatedMinutes)}

// After
args := []any{issue.Title, issue.EstimatedMinutes}
```

### `returns-any-shape`

Declare the struct the keys describe, a field for each key, and return
it; where it is encoded as JSON, give it json tags. A key set only on some
paths is a pointer field with `omitempty`, so a reader still sees it
missing rather than zero (a plain field with `omitempty` will do where zero
is never sent, as below); a key that can be null is a pointer without
`omitempty`. Callers and the compiler see its fields; a typo in a
key becomes a build error.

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

Where the map goes into another map, the message says so and names the
functions of the module that walk maps key by key, as a lookup of the path
`"data.to.preset"` does. Read them first: such a walk asserts each value on the
way to `map[string]any` and passes over a struct in silence. If one can reach
this map, keep it, with a `//gosloplint:ignore steer:returns-any-shape` that
names the reader; if the outer map is only encoded as JSON, the struct is safe.

`returns-any-shape`, a Kubernetes object: build the kind's typed struct
from `k8s.io/api`, which has every field and its json tag already, and
convert it where a client takes a map.

```go
// Before
func proxyPolicy(name string) map[string]any {
	return map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", ...}
}

// After
func proxyPolicy(name string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name}, ...}
}
obj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(proxyPolicy(name))
```

`returns-any-shape`, one key read at once by every caller: return the value.

```go
// Before
func logIDFrom(resp *Resp) map[string]any { return map[string]any{"log_id": resp.Header.Get("x-logid")} }

id, _ := logIDFrom(resp)["log_id"].(string)

// After
func logIDFrom(resp *Resp) string { return resp.Header.Get("x-logid") }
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

A caller that appends its own pairs to the result appends `slog.Attr`
values instead: `slog.String`, `slog.Int`, and `slog.Any` for a value of
any type. Where a call site passes the pairs on as `...any`
(`slog.Warn(msg, attrs...)`), it logs with `LogAttrs` too.

```go
// Before
slog.Warn("audit", append(auditAttrs(r, event), "reason", reason)...)

// After
logger.LogAttrs(ctx, slog.LevelWarn, "audit", append(auditAttrs(r, event), slog.String("reason", reason))...)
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

Where the function returns `nil` beside an error, a struct result returns its
zero value there, and a pointer result stays `nil`: read the error before
passing the pointer on as the interface, as a nil `*T` in an interface is not
nil.

### `sole-implementation`

Return the struct from the constructor, and declare
the interface where a caller accepts it, once there is a second
implementation. When the struct is unexported, export it first: an
exported function returning an unexported type leaves callers unable to
name what they hold. When its exported name is the interface's, or the
constructor is `New` and the interface's name, the message names it in the
interface's place: the struct takes the name, code that named the
interface writes a pointer to it, and the interface moves to where a
caller accepts it. When another
declaration has the name, the message names `Default<Name>`.

```go
// Before
type AuditLogger interface{ Log(ctx context.Context, e Event) error }

func NewAuditLogger(q *db.Queries) AuditLogger { return &dbAuditLogger{q: q} }

// After: dbAuditLogger is now the exported AuditLogger.
func NewAuditLogger(q *db.Queries) *AuditLogger { return &AuditLogger{q: q} }
```

In a library other modules import, keep the interface: turning it into a
struct breaks every `var s mirror.Syncer` and fake outside, which is what the
ignore should say. In an application's own package, nothing outside names it.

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
function are two things to keep in step. When the wrapper is exported and
the original is not, callers in other packages cannot call the original:
keep one exported name, the original's own or the wrapper's, whichever says
what it does, and delete the other. When nothing outside the package uses
the wrapper, delete it and call the original.

```go
// Before
func IsBlockedUser(id UserID) bool { return IsBlocked(id) }

// After: callers call IsBlocked(id).
```

```go
// Before
func (c Config) Normalized() Config { return c.withDefaults() }

func (c Config) withDefaults() Config { ... }

// After: withDefaults renamed, its callers updated.
func (c Config) Normalized() Config { ... }
```

A wrapper returning one `bool` may be a question of its own that shares
today's answer (`searchesPlan` calling `drawsPlan`): then keep it, and say so
in a comment inside its body, which ends the finding.

An unexported original with more than two other callers is left alone:
it is the package's own word for the thing, and the export its API name.

## When an ignore is right

"False positive" alone is not a reason: each finding names code that has a
better Go shape. An ignore is right when:

- an API you do not control dictates the signature, and steer cannot see
  it: a method an interface in a package that imports this one names, or a
  function registered by reflection or code generation (say which API, as
  `//gosloplint:ignore steer:returns-any the plugin loader calls Snapshot by name`);
- an exported function's result type is published API that cannot change
  in this release (say when it can);
- `returns-any-nil` on an exported function whose callers in other
  packages store the result in an `any` and test it against `nil`: steer
  reads only this package's calls (name the consumer);
- `typed-nil` on a variable some statement does set on every path in a way
  steer does not follow (through a closure, a `goto`), when restructuring
  the function would make it harder to read.

Scope: each check reads one package through its type information. The
interfaces a method may implement are those of the package and everything it
imports; an interface declared in a package that imports this one is not
seen. To count an interface's implementations, steer also reads, from
source, the package's `_test.go` files in its directory and, for an
exported interface, every package of its module (once per module and
process; `vendor`, `testdata` and nested modules are skipped). The
recursion call graph is the package's static calls, plus, for a call
through an interface method, every method of that name whose receiver
implements the interface. Generated files are skipped.

Flags:

- `-steer.disable` (default empty): comma-separated checks not to run;
  `returns-any` takes `returns-any-nil`, `returns-any-shape` and
  `returns-any-pairs` with it.
- `-steer.recursion-packages` (default empty): comma-separated import path
  patterns in which `unguarded-recursion` runs; `...` matches any string, so
  `...` is every package and `example.com/app/parse/...` a subtree.

In golangci-lint they are the `steer.disable` and `steer.recursion-packages`
settings.
