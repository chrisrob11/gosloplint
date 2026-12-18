package emptyid_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/emptyid"
)

func TestDefaultSuffixes(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), emptyid.Analyzer, "a")
}

func TestSuffixesFlag(t *testing.T) {
	setFlag(t, "ref,Prefix")
	analysistest.Run(t, analysistest.TestData(), emptyid.Analyzer, "custom")
}

func setFlag(t *testing.T, v string) {
	t.Helper()
	if err := emptyid.Analyzer.Flags.Set("suffixes", v); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := emptyid.Analyzer.Flags.Set("suffixes", emptyid.DefaultSuffixes); err != nil {
			t.Error(err)
		}
	})
}

func TestNewWithoutSuffixesUsesTheDefault(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), emptyid.New(emptyid.Settings{}), "a")
}

func TestEveryCheckIsReportedUnderItsCategory(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range analysistest.Run(t, analysistest.TestData(), emptyid.Analyzer, "a") {
		for _, d := range r.Diagnostics {
			if !strings.HasPrefix(d.Message, "guard on empty ") || !strings.Contains(d.Message, " exits silently") {
				t.Errorf("message %q does not start \"guard on empty <name> exits silently\"", d.Message)
			}
			seen[d.Category] = true
		}
	}
	for _, c := range append([]string{""}, emptyid.Checks...) {
		if !seen[c] {
			t.Errorf("no fixture finding of check %q", c)
		}
	}
}

func TestNewSuffixes(t *testing.T) {
	a := emptyid.New(emptyid.Settings{Suffixes: []string{"ref", " Prefix "}})
	analysistest.Run(t, analysistest.TestData(), a, "custom")
}
