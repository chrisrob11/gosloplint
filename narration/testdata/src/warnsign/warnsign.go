// Package warnsign holds warning markers, one per declaration and more.
package warnsign

import "fmt"

// One has a single marker, which is what one is for.
//
// WARNING: the caller must hold mu.
func One() {}

// Two marks its doc and its body.
//
// NOTE: n is never negative. // want `warnsign: "NOTE:" is one of 3 warning markers in Two: a marker on every comment marks none; keep only ".+" at line 15, on the one comment a reader must not miss, and make this one a plain sentence that says what goes wrong`
func Two(n int) int {
	// ⚠ the slice aliases the input.
	// **IMPORTANT:** keep this sorted. // want `"IMPORTANT:" is one of 3 warning markers in Two: a marker on every comment marks none; keep only ".+" at line 15`
	return n
}

// T has a marker on its doc, one on each of two fields, and two on a third:
// each field is its own unit, apart from the type's doc.
//
// NOTE: T is not copied.
type T struct {
	// Note: zero means unlimited.
	Limit int
	// CAUTION: not safe for concurrent use.
	mu int
	// NOTE: zero is off. // want `"NOTE:" is one of 2 warning markers in T.Mode`
	//
	// NOTE: one is on, in a paragraph of its own, so the block counts once.
	Mode  int // ⚠ never two.
	Inner struct {
		// NOTE: the inner field is its own unit.
		Deep int
		// NOTE: and so is its sibling.
		Deeper int // NOTE: but not its line comment. // want `"NOTE:" is one of 2 warning markers in T.Inner.Deeper`
	}
}

// Store is an interface whose methods are each their own unit.
type Store interface {
	// Get reads a row.
	//
	// NOTE: Get may return a stale row.
	Get() int
	// Put writes a row.
	// Caution: Put does not sync.
	Put(int)
	// Del removes a row.
	// NOTE: Del is idempotent.
	// NOTE: and slow. // want `"NOTE:" is one of 2 warning markers in Store.Del`
	Del()
	// IMPORTANT: an embedded interface is a unit too.
	fmt.Stringer
}

// Reset is its own declaration, so its one marker is its first.
//
// NB: Reset keeps the limit.
func (t *T) Reset() { t.mu = 0 }

// Grow has a marker on its doc, a second marker in its body.
//
// Important: the receiver grows.
func (t T) Grow() {
	// Warning: t is a copy. // want `"Warning:" is one of 2 warning markers in T.Grow: .*keep only "Important:"`
	_ = t
}

const (
	// IMPORTANT: a is first.
	a = 1
	// NOTE: b follows a, its own unit.
	b = 2
	// NOTE: c is last.
	c = 3 // NOTE: and marked twice. // want `"NOTE:" is one of 2 warning markers in c`
)

// The group has a marker on its doc, apart from its specs.
//
// NOTE: these types are kept small.
type (
	// U holds one marker.
	//
	// NOTE: U is a counter.
	U int

	// NOTE: a comment between specs belongs to the group. // want `"NOTE:" is one of 2 warning markers in this type group`

	// V holds one too.
	//
	// Warning: V wraps.
	V uint8
)

// ⚠ a section comment between declarations.
// ⚠ and its second line. // want `"⚠" is one of 2 warning markers in this comment block`

// Policy lists its values, a paragraph each, and a note where one needs it:
// a long doc whose paragraphs each carry a marker is one block, counted once.
//
// NOTE: the generated docs describe this field wrongly.
//
//   - REJECT: refuse a connection that sends a header.
//     Note: a later read does not fail again.
//
//   - REQUIRE: refuse a connection that sends none.
//     Note: a later read does not fail again.
type Policy int

// cases is a test table: each row is its own unit, so a note on each row is
// one per row, not one per comment of the table.
var cases = []struct{ in, want string }{
	{"V{6}", "-{6}-"}, // NOTE: -<6>- in text/template
	{"W{8}", "-{8}-"}, // NOTE: -[8] in text/template
	// NOTE: a comment above a row belongs to that row.
	{"X{9}", "-{9}-"},
	// NOTE: a row may hold one note.
	// NOTE: a second in the same paragraph counts. // want `"NOTE:" is one of 2 warning markers in a row at line \d+`
	{"Y{1}", "-{1}-"},
}

// Notes has two notes in one paragraph: the second is reported.
func Notes() {
	// Note: id-token is left out; it has no read level.
	// Note: projects is left out; it is an App-only scope. // want `"Note:" is one of 2 warning markers in Notes`
	_ = cases
}

// None mentions a note, notes: and a warning without a marker, and the
// word NOTE in the middle of a line: NOTE: is not at its start.
func None() {}

var _, _, _ = a, b, c

// Sling notes a detail first and warns of an ordering later: the note is
// reported, and the warning, the one a reader must not miss, is kept.
func Sling(dead bool) bool {
	// Note: a pinned bead counts as hooked. // want `"Note:" is one of 2 warning markers in Sling: a marker on every comment marks none; keep only "IMPORTANT:" at line \d+`
	force := false
	if dead {
		// IMPORTANT: the stale-hook check must run before the idempotency
		// check, so a dead agent with a matching target triggers a re-sling.
		force = true
	}
	return force
}

// Critical keeps its CRITICAL marker over a NB: and a second CRITICAL.
func Critical() {
	// NB: the order matters. // want `"NB:" is one of 3 warning markers in Critical: .*keep only "CRITICAL:"`
	// CRITICAL: never call this twice.
	// CRITICAL: nor from two goroutines. // want `"CRITICAL:" is one of 3 warning markers in Critical: .*keep only "CRITICAL:" at line \d+`
}
