# testhelper

Reports a `must*` test helper that hides an error of the code under test. A
helper that wraps a function of the package under test and calls `t.Fatal` on its error
means no test that uses it can assert that function's error cases: the error
never reaches a test, the failure names the helper rather than the call, and
the test reads as if the call cannot fail.

Reported: a function in a `_test.go` file whose name starts with `must` or
`Must`, that takes a `*testing.T`, `*testing.B` or `testing.TB`, returns at
least one result and no `error`, calls `Fatal`, `Fatalf` or `FailNow` on a
`testing` value, even inside a closure, and calls a function or method of the
package under test, declared outside the test files, that returns an `error`,
when no test of the package asserts that function's error cases. The
package under test is the test's own package, or for an external `pkg_test`
package, `pkg`.

Not reported:

- a setup helper over a function whose error cases a test asserts directly:
  a test function (not a `must` helper) calls it and checks that it fails,
  with `err == nil`, `(err != nil) != tc.wantErr`, a comparison with the
  error it expects (`err != ErrInvalidKey`), an assertion named for
  errors (`require.Error`, `assert.ErrorIs`, `assert.EqualError`),
  `errors.Is`/`errors.As`, or a type assertion or type switch on the error
  (`ue, ok := err.(*UnsupportedError)`). Then the helper hides nothing, and
  is the idiomatic way to keep the other tests short (`t.Helper()` and
  `t.Fatalf` on the setup call);
- a helper whose doc says the error is an invariant no test can reach
  ("fails the test on its error, which only a broken internal invariant can
  produce"; also "unreachable", "cannot fail", "never fails"): there are no
  error cases to assert, and the doc says so to the reader;

- a fixture builder whose errors all come from outside the package under
  test: `mustJSON` over `json.Marshal`, `mustParseURL` over `url.Parse`,
  `mustRead` over `os.ReadFile`, `mustUUID` over a UUID package, `mustBox`
  over a sibling `secretbox.New`. That code's error cases are tested where
  it lives, and the helper is the idiomatic way to keep fixtures short;
- a helper whose error comes from another helper in a test file, or from a
  call through a func value;
- a lookup that fails the test when nothing matches, hiding no error;
- an assertion helper with no result, a helper that returns an `error`, and
  setup fixtures without the `must` prefix (`openDB(t)`), which build the
  world around the code under test rather than wrap it.

## How to fix

Add a test of the wrapped function's error cases. The helper can stay for
setup: once a test asserts the errors directly, the finding goes away.

```go
// The helper stays: it keeps the tests that need a plan short.
func mustPrepare(t *testing.T, req Request) Plan {
	t.Helper()
	plan, err := Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// Added: what Prepare does with a bad request.
func TestPrepareRejectsAnEmptyRequest(t *testing.T) {
	if _, err := Prepare(Request{}); err == nil {
		t.Fatal("Prepare(Request{}) = nil error, want one")
	}
}
```

If the error cases cannot be reached from a test (the function cannot fail
on any input a test can build: it fails only when the system's random
source does, or on a broken internal invariant), say so in the helper's
doc, which the finding then leaves alone, or return `(T, error)` from the
helper instead, so each caller that can see a failure checks it.

```go
// mustCyclePaths runs CyclePaths and fails the test on its error, which
// only a broken internal invariant can produce.
func mustCyclePaths(t *testing.T, g Graph) [][]string {
```

The rule keys on the `must` prefix, so renaming a helper to dodge it
(`mustGit` to `git`) silences the finding and keeps the defect. Fix the
helper instead: return the error and check it at the call site, or split
setup from reading output. A setup helper that returns nothing may fail the
test itself, since no caller reads a value from it; a helper whose result a
test reads returns `(T, error)`. One codebase split `mustGit` that way into
`runGit(t, ...)`, for setup, and `gitOut(...) (string, error)`, for a test
that reads git's output and checks its error where it reads.

## When an ignore is right

"False positive" alone is not a reason. A test in the same package that
asserts the errors already clears the finding. The legitimate one left: the
error cases are asserted where this analyzer cannot see them, in the other
test package of the same directory (`pkg` beside `pkg_test`) or in a
table the assertion reaches only through a helper. Name that test in the
reason, so a reader can check it.

```go
//gosloplint:ignore testhelper TestParseErrors in parse_external_test.go asserts Parse's error cases; this only builds inputs
func mustParse(t *testing.T, s string) *Doc {
```

Flags: none.
