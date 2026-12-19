package clone

import (
	"cmp"
	"fmt"
	"go/token"
	"slices"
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

// Below is the Home of a function two packages share when neither imports
// the other.
const Below = "a package both already import or a new internal one (neither of the two imports the other)"

// Clone is two runs of statements with the same shape. A is the earlier
// occurrence, by file name and then line; B, the later, is where a clone is
// reported.
type Clone struct {
	A, B Span
	diff *difference
	// shift is how many statements further into its block B's first run
	// starts than A's: the pairs folded into the clone with the same shift
	// are its runs in step, those whose differences are its own.
	shift int
	// more are further copies of A in B's declaration, each in a block of
	// its own: the other closures of a list of them.
	more []Clone
	// Home is where a function shared across packages can go without an
	// import cycle, "" when the caller of Clones has not said.
	Home string
	// advice is what moving the statements into one function must keep.
	advice advice
}

// addMore folds c, a pair of other blocks than the clone's, into more:
// widening the one of the same blocks, else as a copy of its own.
func (c *Clone) addMore(p Clone) {
	for i, m := range c.more {
		if m.A.sameBlock(p.A) && m.B.sameBlock(p.B) {
			c.more[i].A, c.more[i].B = m.A.widen(p.A), m.B.widen(p.B)
			return
		}
	}
	c.more = append(c.more, p)
}

// settleMore keeps of more the copies of A's lines that lie apart from
// both sides: a run of a block nested in either side (an if's body in a
// copied function) is already part of the clone, and one copying other
// lines than A is not a copy of them. It keeps them in line order.
func (c *Clone) settleMore() {
	c.more = slices.DeleteFunc(c.more, func(m Clone) bool {
		return m.B.overlaps(c.B) || m.B.overlaps(c.A) || !m.A.overlaps(c.A) || m.A.overlaps(m.B)
	})
	slices.SortFunc(c.more, func(p, q Clone) int { return p.B.compare(q.B) })
}

// lines names B's lines, and those of the further copies in more.
func (c Clone) lines() string {
	switch len(c.more) {
	case 0:
		return fmt.Sprintf("lines %d-%d", c.B.Start, c.B.End)
	case 1:
		return fmt.Sprintf("lines %d-%d and %d-%d", c.B.Start, c.B.End, c.more[0].B.Start, c.more[0].B.End)
	}
	return fmt.Sprintf("lines %d-%d (and %d more copies down to line %d)", c.B.Start, c.B.End, len(c.more), c.more[len(c.more)-1].B.End)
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
// check needs and what a literal move of the statements would change (see
// advice). file is how to name c.A's file: its base name within one
// package, a relative path across packages. Copies that differ in one call
// alone are told so first: one of the two calls is often the wrong one.
func (c Clone) Message(file, check string) string {
	lines := fmt.Sprintf("%s duplicate lines %d-%d of %s (%s)", c.lines(), c.A.Start, c.A.End, file, c.A.Decl)
	prefix, fix := "", "move the shared statements into one function both call"
	switch check {
	case Cross:
		prefix, lines = Cross+": ", lines+", in another package"
		home := cmp.Or(c.Home, Below)
		fix = "move the shared statements into one function in " + home + ", and call it from both"
		if c.advice.cut != "" {
			fix = c.advice.cut + "; put that function in " + home
		}
	case Test:
		prefix = Test + ": "
		fix = "make the two one table-driven test, a case per value that differs, or move the shared steps into a " +
			"helper that calls t.Helper()"
		if c.advice.cut != "" {
			fix = "make the two one table-driven test, a case per value that differs, or " + c.advice.cut
		}
	default:
		fix = cmp.Or(c.advice.cut, fix)
	}
	if len(c.advice.notes) > 0 {
		fix += "; " + strings.Join(c.advice.notes, "; ")
	}
	if a, b, ok := c.diff.oneCall(); ok {
		return prefix + lines + ", but for one call, " + b + " here and " + a + " there: a near-copy that differs in " +
			"one call is where a mismatch hides, so check each copy calls the one it needs, then " + fix + "; if both are right, pass that call in as a func"
	}
	return prefix + lines + ": " + fix
}

// shareable reports whether one function both copies call reads better
// than c's copies. It does not when the copies read two fields or more of
// values of two declared types, as an int and a float histogram's builders
// or a StatefulSet's and a DaemonSet's diff do: sharing them needs an
// interface of getters or generics over fields Go has not got. Nor does it
// when they differ in maxParams values or more, one for every
// linesPerParam lines or fewer: the copies are data, and the function's
// parameter list would be harder to read than they are.
func (c Clone) shareable() bool {
	n := c.diff.params()
	return !c.diff.overTypes() && (n < maxParams || n*linesPerParam <= c.B.End-c.B.Start+1)
}

// perType reports whether c's copies are one short step written once per
// type: perTypeLines or fewer, in functions whose signatures name
// different types, and every way they differ, a call, a field, a type or
// a message, spells that difference of the types (ListActorTemplates
// against ListActors, "listing actor templates" against "listing
// actors"). Sharing it needs a generic function with a parameter per
// difference, or reflection, which reads worse than the copies.
func (c Clone) perType(fset *token.FileSet) bool {
	if c.diff == nil || c.B.End-c.B.Start+1 > perTypeLines || len(c.diff.pairs)+len(c.diff.fields) == 0 {
		return false
	}
	subs := typeSubs(fset, c.A.fd, c.B.fd)
	if len(subs) == 0 {
		return false
	}
	for _, m := range []map[string]bool{c.diff.pairs, c.diff.fields} {
		for k := range m {
			a, b, _ := strings.Cut(k, "\x00")
			if !substitutes(subs, a, b) {
				return false
			}
		}
	}
	return true
}
