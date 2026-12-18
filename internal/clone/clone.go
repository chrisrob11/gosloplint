package clone

import (
	"fmt"
	"strings"
)

// The checks of a clone other than a copy within a package, the core one,
// whose check is "": they need different fixes.
const (
	// Cross is a copy across packages: move the statements into a package
	// both import.
	Cross = "cross"
	// Test is a copy between two _test.go files of a package: make one
	// table-driven test, or a helper calling t.Helper.
	Test = "test"
)

// Clone is two runs of statements with the same shape. A is the earlier
// occurrence, by file name and then line; B, the later, is where a clone is
// reported.
type Clone struct {
	A, B Span
}

// key names the clone by its two files and declarations, never by line, so
// the runs one pair of declarations share fold into one clone.
func (c Clone) key() string {
	return c.A.File + "\x00" + c.A.Decl + "\x00" + c.B.File + "\x00" + c.B.Decl
}

// Check is c's check: Cross when its copies sit in two packages (cross
// is set), Test when both sit in _test.go files of one package, and ""
// for a copy within a package, the core check.
func (c Clone) Check(cross bool) string {
	switch {
	case cross:
		return Cross
	case strings.HasSuffix(c.A.File, "_test.go") && strings.HasSuffix(c.B.File, "_test.go"):
		return Test
	}
	return ""
}

// Message is the finding of check reported at c.B, naming the fix that
// check needs. file is how to name c.A's file: its base name within one
// package, a relative path across packages.
func (c Clone) Message(file, check string) string {
	lines := fmt.Sprintf("lines %d-%d duplicate lines %d-%d of %s (%s)", c.B.Start, c.B.End, c.A.Start, c.A.End, file, c.A.Decl)
	switch check {
	case Cross:
		return Cross + ": " + lines + ", in another package: move the shared statements into one function of a package " +
			"both import (the earlier copy's, or a new internal package), and call it from both"
	case Test:
		return Test + ": " + lines + ": make the two one table-driven test, a case per value that differs, " +
			"or move the shared steps into a helper that calls t.Helper()"
	}
	return lines + ": move the shared statements into one function both call"
}
