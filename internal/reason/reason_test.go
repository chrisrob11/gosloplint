package reason_test

import (
	"testing"

	"github.com/chrisrob11/gosloplint/internal/reason"
)

// TestVacuous: a reason made only of phrases that fit any finding says
// nothing; one with any other word says something.
func TestVacuous(t *testing.T) {
	for text, want := range map[string]bool{
		"false positive":                 true,
		"FP":                             true,
		"intentional.":                   true,
		"this is intended":               true,
		"by design, ok":                  true,
		"n/a":                            true,
		"It's fine here":                 true,
		"false-positive; not a bug!":     true,
		"todo":                           true,
		"...":                            true,
		"see above":                      true,
		"legacy":                         true,
		"the plugin API takes a Handler": false,
		"an empty userID purges nothing, by design": false,
		"intentional: the caller retries":           false,
		"legacy wire format":                        false,
		"ok for tests":                              false,
	} {
		if got := reason.Vacuous(text); got != want {
			t.Errorf("Vacuous(%q) = %v, want %v", text, got, want)
		}
	}
}
