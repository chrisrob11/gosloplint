package errtext

import (
	"slices"
	"testing"
)

func TestPiecesSplitAFormatAtItsVerbs(t *testing.T) {
	for format, want := range map[string][]string{
		"lease expired on %s":                   {"lease expired on", ""},
		"%-8s: quota at %.2f%% of the limit":    {"", "quota at", "% of the limit"},
		"Not Found.":                            {"not found"},
		"key %[1]q: %w":                         {"key", "", ""},
		"trailing %":                            {"trailing", ""},
		"shard %d is offline (%v)":              {"shard", "is offline (", ")"},
		"no verbs, but punctuation: at the end": {"no verbs, but punctuation: at the end"},
	} {
		if got := pieces(format); !slices.Equal(got, want) {
			t.Errorf("pieces(%q) = %q, want %q", format, got, want)
		}
	}
}

// TestBuildsNeedsTheWholeText: three words of it or more, or one joined
// code built whole, never a plain word.
func TestBuildsNeedsTheWholeText(t *testing.T) {
	for _, tc := range []struct {
		piece, text string
		want        bool
	}{
		{"lease expired on", "lease expired on", true},
		{"metadata key not found", "metadata key not found: repo_id", true},
		{"file not found", "executable file not found", false},
		{"issue not found", "not found", false},
		{"not found", "task 7 not found", false},
		{"remote already exists", "already exists", false},
		{"external_read_budget_exhausted", "external_read_budget_exhausted", true},
		{"removing", "removing", false},
		{"rate_limited", "rate_limited: retry", false},
	} {
		if got := builds(tc.piece, tc.text); got != tc.want {
			t.Errorf("builds(%q, %q) = %v, want %v", tc.piece, tc.text, got, tc.want)
		}
	}
}
