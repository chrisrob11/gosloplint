// Package hedge holds comments that admit the code is a stand-in, say it
// is temporary, or guess at what it does.
package hedge

// Sign is a placeholder implementation. // want `hedge: "placeholder implementation" hedges: say as plain fact what the code does, what it leaves out and what a caller meets there; the missing part is work of its own, not this fix`
func Sign() {}

// Walk keeps this simple
// for simplicity, and just scans one level. // want `hedge: "for simplicity" hedges`
func Walk() {}

func Body() {
	// In production you would batch these. // want `"In production you would" hedges`
	// Not yet implemented too.
}

// Stub is a simplified version of the real thing. // want `"simplified version" hedges`
func Stub() {}

// Hash is not yet implemented for strings. // want `"not yet implemented" hedges`
func Hash() {}

// Real would differ in a real implementation. // want `"in a real implementation" hedges`
func Real() {}

// Mode is fixed.
// For now, server mode is required. // want `temporary: "For now" marks the code temporary with nothing tracking what ends it: link the issue that removes it, or write TODO\(owner\) naming what ends it; if this is how the code is meant to work, say that plainly`
func Mode() {}

// Find reads the page.
func Find() {
	// For now we use a simplified approach. // want `temporary: "For now"`
}

// OnFieldChanged ignores the change.
func OnFieldChanged() {
	// no-op for now // want `temporary: "for now"`
}

// Fields prints a struct field.
func Fields() {
	// We just print it for now. // want `temporary: "for now"`
}

// Patch is a temporary workaround for the driver. // want `temporary: "temporary workaround"`
func Patch() {}

// Inline holds the rule inline until we migrate the store. // want `temporary: "until we migrate"`
func Inline() {}

// Retry is a temporary workaround; TODO(ana): remove once the driver retries.
func Retry() {}

// Batch is temporarily disabled (#4410).
func Batch() {}

// A "for now" whose sentence gives its reason or its end is not reported.

// Dump writes to stderr for now (see issue #5520).
func Dump() {}

// One uses a single worker for now, until the store takes batches.
func One() {}

// Pace sends one request at a time for now because the API limits each key.
func Pace() {}

// A "for now" about the program's state, not the code's, is not reported:
// it neither opens a clause nor sits beside we, just, only or no-op.

// Lease reports a lease held elsewhere.
func Lease() {
	// Another replica owns this template for now.
}

// ErrBusy refuses a message the daemon has no room for now: other large
// messages hold its read budget. The sender may try again.
const ErrBusy = 11

// alertsOf is what a look at the accounts calls for now, the marks kept in
// path.
func alertsOf(now int) int { return now }

// Merge joins two maps; this should work for any two. // want `uncertain: "this should work" guesses: test the claim, then state it plainly; if it cannot be known, say what is unknown and why`
func Merge() {}

// Cleaner releases what Provision took. Cleanup should work even if
// Provision failed: a requirement on implementations, not a guess.
type Cleaner interface{ Cleanup() error }

// Close is probably fine to call twice. // want `uncertain: "probably fine"`
func Close() {}

// Order keeps the input order, I think. // want `uncertain: "I think"`
func Order() {}

// Probe asks the server; a 401 here probably means the key was revoked,
// which the caller reports.
func Probe() {}

var _ = alertsOf

// From hugo: the doubt is about a choice, which no test settles.
func readLocal(log func(string)) {
	// Modules may have Git data when the project has none, so don't fail.
	// I'm not sure we should even warn, but let's do that. // want `uncertain: "I'm not sure" doubts a choice, which no test settles: say what the code does, why, and what would change it`
	log("no local Git log")
}

// root is a package var only so tests can point it at a temporary fixture,
// or at a temporary codebase. From beads: neither says the code will go.
var root = "/var/lib"

// Holds keeps two temporary hacks. // want `temporary: "temporary hacks"`
func Holds() string { return root }
