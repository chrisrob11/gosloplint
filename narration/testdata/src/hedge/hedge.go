// Package hedge holds comments that admit the code is not the real thing.
package hedge

// Load reads from disk for now. // want `hedge: "for now" hedges`
func Load() {}

// Sign is a placeholder implementation. // want `"placeholder implementation" hedges`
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
