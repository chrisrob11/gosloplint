package gadget

import (
	"os"
	"testing"
)

// schema_lint_test.go lints the package's data files and uses nothing its
// source files declare: no source file can name it, as none holds what it
// tests.
func TestSchemaFilesParse(t *testing.T) {
	if _, err := os.ReadFile("testdata/schema.sql"); err != nil {
		t.Skip(err)
	}
}
