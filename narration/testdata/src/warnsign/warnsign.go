// Package warnsign holds warning markers, one per declaration and more.
package warnsign

import "fmt"

// One has a single marker, which is what one is for.
//
// WARNING: the caller must hold mu.
func One() {}

// Two marks its doc and its body: one finding, at the second marker, names
// all three.
//
// NOTE: n is never negative.
func Two(n int) int {
	// ⚠ the slice aliases the input. // want `warnsign: 3 warning markers in Two \("NOTE:" at line \d+, "⚠" at line \d+, "IMPORTANT:" at line \d+\): a marker on every comment marks none; keep one, on the comment whose violation breaks something \(lost data, a deadlock, a leak\), and make the others plain sentences that say what goes wrong`
	// **IMPORTANT:** keep this sorted.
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
	// WARNING: zero is off.
	//
	// WARNING: one is on, in a paragraph of its own, so the block counts once.
	Mode  int // ⚠ never two. // want `2 warning markers in T.Mode`
	Inner struct {
		// NOTE: the inner field is its own unit.
		Deep int
		// WARNING: and so is its sibling.
		Deeper int // ⚠ but not its line comment. // want `2 warning markers in T.Inner.Deeper`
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
	// WARNING: Del is final.
	// CAUTION: and slow. // want `2 warning markers in Store.Del`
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
	// Warning: t is a copy. // want `2 warning markers in T.Grow \("Important:" at line \d+, "Warning:" at line \d+\)`
	_ = t
}

const (
	// IMPORTANT: a is first.
	a = 1
	// NOTE: b follows a, its own unit.
	b = 2
	// IMPORTANT: c is last.
	c = 3 // ⚠ and marked twice. // want `2 warning markers in c `
)

// The group has a marker on its doc, apart from its specs.
//
// WARNING: these types are kept small.
type (
	// U holds one marker.
	//
	// NOTE: U is a counter.
	U int

	// CAUTION: a comment between specs belongs to the group. // want `2 warning markers in this type group`

	// V holds one too.
	//
	// Warning: V wraps.
	V uint8
)

// ⚠ a section comment between declarations.
// ⚠ and its second line. // want `2 warning markers in this comment block`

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
	// WARNING: a row may hold one warning.
	// WARNING: a second in the same paragraph counts. // want `2 warning markers in a row at line \d+`
	{"Y{1}", "-{1}-"},
}

// Notes has two plain notes, which drown no warning: ordinary Go prose.
func Notes() {
	// Note: id-token is left out; it has no read level.
	// Note: projects is left out; it is an App-only scope.
	_ = cases
}

// ManyNotes has three, and none of them warns of anything: no marker is
// worth keeping.
func ManyNotes() {
	// NOTE: id-token is left out.
	// NOTE: projects is left out. // want `3 warning markers in ManyNotes \(.*\): a marker on every comment marks none; drop the markers, keep as plain sentences those that say why, and cut those that recount a change`
	// NOTE: the list was sorted.
	_ = cases
}

// None mentions a note, notes: and a warning without a marker, and the
// word NOTE in the middle of a line: NOTE: is not at its start.
func None() {}

var _, _, _ = a, b, c

// Sling warns of a detail first and of an ordering later. From picoclaw:
// which to keep is the reader's call, on the comment whose violation breaks
// something, so the finding picks none.
func Sling(dead bool) bool {
	// Warning: a pinned bead counts as hooked.
	force := false
	if dead {
		// IMPORTANT: the stale-hook check must run before the idempotency // want `2 warning markers in Sling \("Warning:" at line \d+, "IMPORTANT:" at line \d+\): .*keep one, on the comment whose violation breaks something`
		// check, so a dead agent with a matching target triggers a re-sling.
		force = true
	}
	return force
}

// Critical has three markers: one finding names them all.
func Critical() {
	// NB: the order matters.
	// CRITICAL: never call this twice. // want `3 warning markers in Critical`
	// CRITICAL: nor from two goroutines.
}

// Append keeps each pending list beside its series. From prometheus: one
// invariant stated on each parallel arm of a switch counts once.
func Append(h, fh bool, ph, hs, pf, fs []int) {
	switch {
	case h:
		// NOTE: always modify ph and hs together
		ph = append(ph, 1)
		hs = append(hs, 1)
	case fh:
		// NOTE: always modify pf and fs together
		pf = append(pf, 1)
		fs = append(fs, 1)
	}
	_, _, _, _ = ph, hs, pf, fs
}

// App is configured by placeholders. From caddy: the ⚠ icons mark rows of
// a markdown table, one per debug-only placeholder, not warnings a reader
// weighs against each other.
//
// Placeholder | Description
// ------------|------------
// `{http.request.body}` | the body (⚠ for debugging), which reading consumes
// `{http.request.body_base64}` | the body, base64-encoded (⚠ for debugging)
type App struct{}

// Route has the same table, pipes at both ends.
//
// | Placeholder | Description |
// | :--- | :--- |
// | `{http.request.body}` | ⚠ the body, which reading consumes |
// | `{http.request.tls.resumed}` | ⚠ debug only |
type Route struct{}

// Far warns twice, hundreds of lines apart in one long function. From
// beads: each marker warns of its own hazard where it applies, read one at
// a time.
func Far(steps []func()) {
	// WARNING: this opens the database at the resolved path, not the
	// one in the current directory.
	steps[0]()
	steps[1]()
	steps[2]()
	steps[3]()
	steps[4]()
	steps[5]()
	steps[6]()
	steps[7]()
	steps[8]()
	steps[9]()
	steps[10]()
	steps[11]()
	steps[12]()
	steps[13]()
	steps[14]()
	steps[15]()
	steps[16]()
	steps[17]()
	steps[18]()
	steps[19]()
	steps[20]()
	steps[21]()
	steps[22]()
	steps[23]()
	steps[24]()
	steps[25]()
	steps[26]()
	steps[27]()
	steps[28]()
	steps[29]()
	steps[30]()
	steps[31]()
	steps[32]()
	steps[33]()
	steps[34]()
	steps[35]()
	steps[36]()
	steps[37]()
	steps[38]()
	steps[39]()
	steps[40]()
	steps[41]()
	steps[42]()
	steps[43]()
	steps[44]()
	steps[45]()
	steps[46]()
	steps[47]()
	steps[48]()
	steps[49]()
	steps[50]()
	// WARNING: this deletes the old data before the new is written.
	steps[51]()
}

// Listen returns a listener. From caddy: a stability banner is a project
// convention, not counted against the contract a caller must not miss.
//
// NOTE: This API is EXPERIMENTAL and may be changed or removed.
// NOTE: close the returned listener twice, once to stop accepting and once
// to free the packet conn.
func Listen() {}

// Patch notes a detail beside its one warning, which stands out still.
//
// WARNING: the caller must hold mu.
func Patch() {
	// Note: the row may be gone by now.
	_ = cases
}
