package dirglob_test

import (
	"testing"

	"github.com/chrisrob11/gosloplint/internal/dirglob"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		glob, dir string
		want      bool
	}{
		{"internal/store", "internal/store", true},
		{"internal/store", "internal/storefront", false},
		{"internal/store", "internal/store/sub", false},
		{"internal/store/...", "internal/store", true},
		{"internal/store/...", "internal/store/sub/deep", true},
		{"internal/store/...", "internal/storefront", false},
		{"internal/store/...", "internal", false},
		{"internal/*/fake", "internal/store/fake", true},
		{"internal/*/fake", "internal/store/sub/fake", false},
		{"...", "anything/at/all", true},
		{"...", ".", true},
		{".", ".", true},
		{".", "cmd", false},
		{"cmd", ".", false},
		{"internal/st*", "internal/store", false},
	} {
		if got := dirglob.Match(tc.glob, tc.dir); got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.glob, tc.dir, got, tc.want)
		}
	}
	if !dirglob.Any([]string{"x", "y/..."}, "y/z") || dirglob.Any(nil, "y") {
		t.Error("Any matches when, and only when, one glob does")
	}
}

func TestValid(t *testing.T) {
	for _, ok := range []string{".", "...", "a", "a/b/...", "a/*/c", "*"} {
		if err := dirglob.Valid(ok); err != nil {
			t.Errorf("Valid(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "/a", "a/", "a//b", "./a", "a/../b", "a/.../b", "a...", "a/b*"} {
		if dirglob.Valid(bad) == nil {
			t.Errorf("Valid(%q) = nil, want an error", bad)
		}
	}
}
