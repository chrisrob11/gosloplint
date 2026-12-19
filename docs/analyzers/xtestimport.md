# xtestimport

Reports an external test package, `package foo_test`, none of whose files
imports `foo`, the package under test. It is reported at the package clause
of each of its files.

An external test package exists to test its package through the exported
API. One that does not import that package says it does while nothing ties
it to the package: its tests moved, its last use of the package went away,
or it checks something else (a census of the source tree, the freshness of
generated files). It still compiles and passes, but it misleads readers,
and it breaks tools that rewrite the package under test and bridge its
external tests through that import (gobco, for condition coverage, built a
bridge with an empty import path).

```go
// Bad: rowcodec_test.go, beside rowcodec.go, no longer uses rowcodec.
package rowcodec_test

import "testing"

func TestVarint(t *testing.T) { /* tests only the standard library */ }

// Good: move the tests into package rowcodec, or delete them; or import
// rowcodec because the tests use it.
package rowcodec_test

import (
	"testing"

	"example.com/app/rowcodec"
)
```

Not reported:

- an external test package any of whose files imports the package under
  test, under any name: an alias, a dot import or a blank import. A second
  file that does not import it, such as a `TestMain` file, belongs to a
  package that does;
- a directory with only external test files, or whose non-test files are all
  excluded by build constraints or declare nothing (a `doc.go` alone, the
  home of a directory of integration tests), where there is no package to
  import;
- an end-to-end test that builds the program with `exec.Command("go",
  "build", ...)` (or `go run`, `go install`) and runs the binary: it tests
  the program from outside, by design;
- internal test files (`package foo` in `foo_test.go`);
- an external test package that imports a package which imports `foo`,
  directly or not: an integration test that drives `foo` through the
  package built on it (`langs_test` testing languages through `hugolib`,
  which imports `langs`). Moved into package `foo`, its tests would import
  a package that imports `foo`, an import cycle, so the external package is
  where they belong.

Flags: none.

## How to fix

Decide what the tests are for. Tests that check the package's own code
belong in package `foo` (in `foo_test.go`, or `foo_internal_test.go`), or
in the external package importing `foo`. A test that reads the package's
directory (a census of its sources, a check that generated code is fresh)
works the same declared `package foo`. Tests that check only other
packages belong with those packages, or nowhere. A test file reported here
imports nothing that reaches `foo`, so moving it into package `foo` makes
no import cycle.

```go
// Before: rowcodec_test.go, beside rowcodec.go, no longer uses rowcodec.
package rowcodec_test

func TestVarint(t *testing.T) { /* tests only encoding/binary */ }

// After: delete it, or test rowcodec's own varint through its API.
package rowcodec_test

import "example.com/app/rowcodec"

func TestVarint(t *testing.T) {
	got := rowcodec.AppendVarint(nil, 300)
	// ...
}
```

## When an ignore is right

"False positive" alone is not a reason. The case that holds: the files that
import the package under test are built only on other platforms, so on this
one the package's remaining files do not (say which build tags).
