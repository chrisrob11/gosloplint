package errorigin_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/errorigin"
)

var pkgs = []string{"errs", "errs/codes", "app", "cmd/tool"}

func TestAllowFlag(t *testing.T) {
	if err := errorigin.Analyzer.Flags.Set("allow", "errs/..."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errorigin.Analyzer.Flags.Set("allow", ""); err != nil {
			t.Error(err)
		}
	})
	analysistest.Run(t, analysistest.TestData(), errorigin.Analyzer, pkgs...)
}

func TestNew(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), errorigin.New(errorigin.Settings{Allow: []string{"errs/..."}}), pkgs...)
}

// TestNoAllowReportsNothing: off by default means silent.
func TestNoAllowReportsNothing(t *testing.T) {
	for _, res := range analysistest.Run(&quiet{T: t}, analysistest.TestData(), errorigin.Analyzer, pkgs...) {
		if len(res.Diagnostics) != 0 {
			t.Errorf("no allow: %d diagnostics, want none", len(res.Diagnostics))
		}
	}
}

type quiet struct{ *testing.T }

func (q *quiet) Errorf(string, ...any) {}

func TestInvalidGlob(t *testing.T) {
	bad := errorigin.Settings{Allow: []string{"a/../b"}}
	if bad.Validate() == nil {
		t.Error("Validate accepted a glob with ..")
	}
	if err := errorigin.Analyzer.Flags.Set("allow", "a/../b"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errorigin.Analyzer.Flags.Set("allow", ""); err != nil {
			t.Error(err)
		}
	})
	if _, err := errorigin.Analyzer.Run(nil); err == nil {
		t.Error("Run with a malformed -allow glob returned no error")
	}
	defer func() {
		if recover() == nil {
			t.Error("New with invalid settings did not panic")
		}
	}()
	errorigin.New(bad)
}
