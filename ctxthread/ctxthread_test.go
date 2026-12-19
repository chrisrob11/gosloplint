package ctxthread_test

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/ctxthread"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ctxthread.Analyzer, "a", "mainpkg", "keys", "exportedkey", "recipe", "a/internal/scene")
}

// TestGoVersion checks that a message names only what the module's Go
// version has: t.Context is in 1.24, context.WithoutCancel in 1.21.
func TestGoVersion(t *testing.T) {
	for _, module := range []string{"go120", "go123"} {
		analysistest.Run(t, filepath.Join(analysistest.TestData(), module), ctxthread.Analyzer, "./...")
	}
}

// TestEveryCheckIsReportedUnderItsName checks that each check has a fixture
// finding, whose category is the check and whose message leads with it.
func TestEveryCheckIsReportedUnderItsName(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range analysistest.Run(t, analysistest.TestData(), ctxthread.Analyzer, "a") {
		for _, d := range r.Diagnostics {
			if !strings.HasPrefix(d.Message, d.Category+": ") {
				t.Errorf("message %q does not lead with its category %q", d.Message, d.Category)
			}
			seen[d.Category] = true
		}
	}
	for _, c := range ctxthread.Checks {
		if !seen[c] {
			t.Errorf("no fixture finding for check %s", c)
		}
	}
}
