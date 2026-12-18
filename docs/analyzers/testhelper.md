# testhelper

Reports a `must*` test helper that hides an error of the code under test. A
helper that wraps a function of this module and calls `t.Fatal` on its error
means no test that uses it can assert that function's error cases: the error
never reaches a test, the failure names the helper rather than the call, and
the test reads as if the call cannot fail.

Reported: a function in a `_test.go` file whose name starts with `must` or
`Must`, that takes a `*testing.T`, `*testing.B` or `testing.TB`, returns at
least one result and no `error`, calls `Fatal`, `Fatalf` or `FailNow` on a
`testing` value, even inside a closure, and calls a function or method of its
own module, declared outside the test files, that returns an `error`.

"Its own module" is the module path the driver reports, else the one in the
nearest `go.mod` above the package. With neither (a GOPATH package), two
import paths are one module when they share their root: the first three
elements under a host with a dot (`github.com/org/repo`), else the first
element.

Not reported:

- a fixture builder whose errors all come from the standard library or
  another module: `mustJSON` over `json.Marshal`, `mustParseURL` over
  `url.Parse`, `mustRead` over `os.ReadFile`, `mustUUID` over a UUID
  library. The test has no error case of that code to assert, and the helper
  is the idiomatic way to keep fixtures short;
- a helper whose error comes from another helper in a test file, or from a
  call through a func value;
- a lookup that fails the test when nothing matches, hiding no error;
- an assertion helper with no result, a helper that returns an `error`, and
  setup fixtures without the `must` prefix (`openDB(t)`), which build the
  world around the code under test rather than wrap it.

## How to fix

Let the error reach the test, so its failure cases stay testable:

```go
// Before: the error from Prepare is checked inside the helper, so no test
// built on it can say what Prepare does with a bad request.
func mustPrepare(t *testing.T, req Request) Plan {
	t.Helper()
	plan, err := Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// After: the test calls the code under test and checks its error where it
// calls it.
plan, err := Prepare(req)
require.NoError(t, err)

// After: or the helper returns the error, for the test to check.
func prepare(t *testing.T, req Request) (Plan, error) {
	t.Helper()
	return Prepare(withDefaults(req))
}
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

"False positive" alone is not a reason. The legitimate one: the wrapped
function belongs to this module but is not what this package tests, and its
error cases are tested where it lives, as with a constructor from a sibling
package used only to build fixtures.

```go
//gosloplint:ignore testhelper secretbox.New is tested in secretbox; here it only builds a fixture
func mustBox(t *testing.T, key []byte) *secretbox.Box {
```

Flags: none.
