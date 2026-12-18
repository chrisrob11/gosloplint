package ctxthread_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/ctxthread"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ctxthread.Analyzer, "a", "mainpkg", "keys", "exportedkey")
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
