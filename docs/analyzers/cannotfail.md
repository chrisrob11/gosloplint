# cannotfail

Reports, in `_test.go` files, tests that cannot fail: they stay green
whatever the code under test does. Each finding is prefixed with its check's
name.

Checks:

- `const-assert`: a testify assertion that its literals make pass whatever
  the code does (`assert.True(t, true)`, `assert.NoError(t, nil)`,
  `assert.NotEqual(t, "a", "b")`), or an `if` whose condition is literals
  only and always false, so the failing body inside it never runs
  (`if false { t.Fatal() }`). Named constants are not literals:
  `assert.Equal(t, wireVersion, protocolV3)` checks that two declarations
  agree. A comparison of a value to itself is selfassert's. A literal check
  that always fails (`assert.True(t, false, "unreachable")`,
  `require.Equal(t, 1, 2)`) is not reported: it fails whenever it runs, so
  it is a "never get here". Nor is an always-true condition, whose body
  runs every time and decides the outcome itself, as in the scoping idiom
  `if _, err := f(); true { check(t, err) }`.
- `no-assert`: a `Test` function that can neither fail nor skip. A test
  fails through a failing `testing` method (`Error`, `Errorf`, `Fatal`,
  `Fatalf`, `Fail`, `FailNow`; `Skip` counts too), any testify call,
  `panic`, `log.Fatal` or `os.Exit`, a function of `assert-funcs`, or a
  function of its package that does one of these, followed through any
  depth of calls. Anything the analyzer cannot follow counts as failing: a
  call handed a testing value (or a struct holding one) outside the
  package, a call through a function value, and a testing value stored,
  returned or sent, so a fake holding `t` is never mistaken for silence.
  A deferred call is followed like any other (`defer afterTest(t)`), and a
  fail method (`Errorf`, `Fatal`, `FailNow`, ...) called on a value of an
  interface shaped like `testing.TB`, one with `FailNow` and `Errorf` or
  `Fatalf`, counts as failing: a package's own `TB` interface, which its
  helpers take so they also run under its own harness. A logger's `Errorf`,
  on an interface with no `FailNow`, does not.
  A call of a function or method named `Must` or `must` followed by an
  upper-case letter (`MustSave`, `regexp.MustCompile`) counts as failing:
  by Go convention it panics when it fails, and a panic fails the test. A
  `Must` helper declared in a `_test.go` file is judged by its body
  instead. A test whose whole body is compile-time interface checks
  (`var _ FS = OsFs{}`, `var _ I = (*T)(nil)`), `t.Parallel()` and
  `t.Helper()` aside, gets its own message: the
  build makes the check whether the test runs or not. A test whose whole
  body is compile-time assertions of which some are not interface checks
  (`var _ func(string) (string, error) = FetchID`) is not reported: it is
  a named record that an API keeps its shape, and failing the build when
  the shape changes is its point.
- `empty-subtest`: a `t.Run` literal that can neither fail nor skip, by the
  same rules. A subtest that assigns a variable of the test around it, or
  sends on a channel, is not reported: the parent checks what it did. Nor
  is a subtest of a test whose name or doc says it guards against a panic
  or crash (`TestWrappedNilColourDoesNotPanic`): each subtest is a case of
  that guard. Nor is one whose whole body is compile-time assertions
  (`var _ HarnessProvider = engine`), which fail the build when broken.
- `dead-err`: in a test file, an error variable assigned and then
  overwritten before anything reads it, or never read at all; and one
  declared by `var err error`, never assigned, then asserted nil. A variable
  a closure names or whose address is taken is not read, nor is any in a
  function with a `goto`.
- `literal-field`: an assertion that a field equals the literal it was set
  to, by `x.f = lit` or a composite literal, with nothing between that could
  change it: no call but a builtin or conversion, no receive, no address
  taken, no assignment but to a plain variable, no compound statement.
- `empty-loop`, off by default: in a `Test` function, a range whose body
  checks its elements (a testify call, a helper, or a `t.Error` inside an
  `if`) when that loop holds every assertion of its test or subtest, and
  nothing shows the collection is non-empty: a non-empty literal, an append
  of elements, any other read of it (`require.Len`, `len(xs)`), or a
  closure's parameter. It is off because it cannot see that a function
  returns a non-empty collection, and ranging over one is how good tests
  check every element; turn it on to audit.

```go
// Bad: nothing here can fail.
func TestNewConfig(t *testing.T) {
	c := Config{Port: 5432}
	assert.Equal(t, 5432, c.Port) // literal-field
	assert.True(t, true)          // const-assert
	rows, err := Load("a")
	_, err = Load("b")            // dead-err: Load("a")'s error is never read
	require.NoError(t, err)
	t.Run("empty", func(t *testing.T) {}) // empty-subtest
	t.Logf("rows: %v", rows)
}

func TestLoad(t *testing.T) { // no-assert: t.Logf never fails
	got, _ := Load("a")
	if len(got) != 1 {
		t.Logf("got %v", got)
	}
}

// Good: assert on what the code under test produced.
func TestLoad(t *testing.T) {
	got, err := Load("a")
	require.NoError(t, err)
	assert.Equal(t, []Row{{ID: "a"}}, got)
}
```

Not read by `no-assert`: benchmarks, examples, fuzz targets, `TestMain`, a
test whose parameter is `_` or unnamed (`func TestNoPanic(_ *testing.T)`
says it only checks that the code survives), and a test or subtest with a
comment, on the line above or inside it, or a name (`TestConcurrentWrites`,
`TestStressRapidCreate`, `t.Run("no panic", ...)`), saying it is for a
panic, crash, race, concurrency, hang, deadlock, a stress or soak run or a
smoke test; a test or subtest whose name holds the word nil
(`TestSetAttr_NilSpan`) or that calls a method on a nil pointer
(`var tr *Trimmer; tr.Mark(id)`, `(*T)(nil).M()`), which shows the code is
safe on nil, and can fail only by the panic it guards against; and an
`os/exec` helper process, a test whose first statement is
`if os.Getenv(...) != "1" { return }` (or `==`): the test that runs it as a
subprocess asserts on what it did. Nor a test or subtest that starts
goroutines (a `go` statement, or a `Go` method) and waits for them (a
`Wait` method): run under `-race`, the race detector is its assertion.
Nor one that only builds a literal list of an interface's values and
calls their methods with no results (`shapes := []shape{square{},
circle{}}`): each element compiles only if its type implements the
interface, so the build checks the closed set. Generated files are
skipped.

The finding names the escape that fits: name the parameter `_` when the
test does not use it; when it does (`t.Parallel()`, `t.TempDir()`), say
in a comment on it that it must not panic, or assert the side effect the
code must not have.

Flags:

- `-cannotfail.disable` (default empty): comma-separated checks not to run.
- `-cannotfail.enable` (default empty): comma-separated off-by-default checks
  to run: `empty-loop`.
- `-cannotfail.assert-funcs` (default empty): comma-separated functions that
  fail a test without being passed one, such as an assertion library with a
  global fail handler: `importpath.Func`, `importpath.Type.Method`, or an
  import path pattern (`...` matches anything) for every function of the
  packages it matches.

In golangci-lint they are the `cannotfail.disable`, `cannotfail.enable` and
`cannotfail.assert-funcs` settings.

## How to fix

### `const-assert`

Assert on what the code under test returned.

```go
// Before
_, err := store.AddIntent(ctx, intent)
assert.NoError(t, nil)

// After
_, err := store.AddIntent(ctx, intent)
assert.NoError(t, err)
```

### `no-assert`

Check the result, or say it is a smoke test.

```go
// Before
func TestRecordToolResult_Error(t *testing.T) {
	_, span := StartSpan(ctx, "test.tool")
	RecordToolResult(span, "file_read", 456, errors.New("read failed"))
	span.End()
}

// After: assert on what the code recorded...
func TestRecordToolResult_Error(t *testing.T) {
	_, span := StartSpan(ctx, "test.tool")
	RecordToolResult(span, "file_read", 456, errors.New("read failed"))
	span.End()
	if got := span.Status(); got != codes.Error {
		t.Errorf("status = %v, want Error", got)
	}
}

// ...or, when surviving is the point, say so with _.
func TestRecordToolResult_NoPanicOnError(_ *testing.T) { ... }

// ...or, when the test uses t, in a comment.

// Must not panic on a cache with no entries.
func TestCacheWarmEmpty(t *testing.T) {
	t.Parallel()
	newCache(t.TempDir()).Warm()
}
```

`no-assert` on a test that runs no code under test (an empty body, a
`TODO`, only `t.Log`): there is no result to assert on. Write the test its
name promises, or delete it.

```go
// Before
func TestFeatureGateOverrideDefault(t *testing.T) {
	// TODO: write this test.
}

// After
func TestFeatureGateOverrideDefault(t *testing.T) {
	gate := newGate(t)
	if err := gate.OverrideDefault("Widget", true); err != nil {
		t.Fatal(err)
	}
	if !gate.Enabled("Widget") {
		t.Error("Widget is off after its default was overridden to on")
	}
}
```

`no-assert` on a compile-time interface check: move the line beside the
type, where it documents the contract and fails the build.

```go
// Before, in osfs_test.go
func TestOsFsImplementsFS(t *testing.T) {
	var _ FS = OsFs{}
}

// After, in osfs.go
var _ FS = OsFs{}
```

### `empty-subtest`

Assert inside the subtest, or drop it. When the subtest only checks that
its case does not panic, say so: name its parameter `_`, put "panic" in
its name or a comment, or name the test around it for the panic it
guards against.

### `dead-err`

Check each error before the next assignment overwrites it, or say the test
does not care by assigning it to `_`.

```go
// Before: Parse's error is overwritten before anything reads it.
tmpl, err = tmpl.Parse(text)
_, err = tmpl.Execute(&buf, data)

// After
tmpl, err = tmpl.Parse(text)
if err != nil {
	t.Fatal(err)
}
_, err = tmpl.Execute(&buf, data)
```

An error declared by `var err error` and never assigned is always nil:
assign it the error of the call it was meant to check, or delete the
check.

### `literal-field`

Delete the check, or assert on a value the code under test produced, not
one the test just set.

```go
// Before: checks the line above it.
c := Config{Name: "db"}
assert.Equal(t, "db", c.Name)

// After: checks what Load did with it.
got, err := Load(c)
require.NoError(t, err)
assert.Equal(t, "db", got.Name)
```

### `empty-loop`

Check the collection's length before the loop (`require.Len(t, got, 2)`),
so a result that comes back empty fails the test instead of passing it
having checked nothing.

## When an ignore is right

"False positive" alone is not a reason: say why this test checks something
anyway. The few that hold:

- The test fails through something the analyzer cannot see: an assertion
  library with a global fail handler (better: name it in `assert-funcs`), or
  a `TestMain` that inspects what the test left behind.
- The literal assertion is generated code you do not own.

A smoke test needs no ignore: name its parameter `_`, or say "panic",
"race", "stress" or "smoke" in its name or a comment.
