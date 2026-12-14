# xtestimport

Reports an external test package, `package foo_test`, none of whose files
imports `foo`, the package under test. It is reported at the package clause
of each of its files.

An external test package exists to test its package through the exported
API. One that no longer imports that package is a leftover from a refactor:
its tests moved, or its last use of the package went away. It still compiles
and passes, but it misleads readers, and it breaks tools that rewrite the
package under test and bridge its external tests through that import (gobco,
for condition coverage, built a bridge with an empty import path).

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
  excluded by build constraints, where there is no package to import;
- internal test files (`package foo` in `foo_test.go`).

Flags: none.
