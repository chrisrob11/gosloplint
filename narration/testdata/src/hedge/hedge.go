// Package hedge holds comments that admit the code is not the real thing.
package hedge

// Load reads from disk for now. // want `hedge: "for now" promises a change without saying when: name what ends it \(until X, or the issue that tracks it\), or delete it`
func Load() {}

func Expected() {
	// This is expected for now // want `"for now" promises a change`
}

// A "for now" whose sentence gives its reason or its end is not reported.

// Dump writes to stderr for now (see issue #5520).
func Dump() {}

// One uses a single worker for now, until the store takes batches.
func One() {}

// Pace sends one request at a time for now because the API limits each key.
func Pace() {}

// Replace has no upstream option, so it does string replacements for now.
func Replace() {}

// Quiet logs at Info for now. It may grow chatty, since it logs each call. // want `"for now" promises`
func Quiet() {}

// Sign is a placeholder implementation. // want `"placeholder implementation" hedges: write the code the comment promises, or say what it does and why it stops there`
func Sign() {}

// Walk keeps this simple
// for simplicity, with one pass. // want `"for simplicity" hedges`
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
