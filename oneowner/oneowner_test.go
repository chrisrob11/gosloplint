package oneowner_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/oneowner"
)

const rules = "type=errs.Code owners=errs/...,app; ints=1007,0x3fc subject=code owners=store"

var pkgs = []string{"errs", "errs/sub", "app", "store", "other"}

func TestRulesFlag(t *testing.T) {
	if err := oneowner.Analyzer.Flags.Set("rules", rules); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := oneowner.Analyzer.Flags.Set("rules", ""); err != nil {
			t.Error(err)
		}
	})
	if got := oneowner.Analyzer.Flags.Lookup("rules").Value.String(); got != rules {
		t.Errorf("rules flag = %q, want %q", got, rules)
	}
	analysistest.Run(t, analysistest.TestData(), oneowner.Analyzer, pkgs...)
}

func TestNew(t *testing.T) {
	a := oneowner.New(oneowner.Settings{Rules: []oneowner.Rule{
		{Type: "errs.Code", Owners: []string{"errs/...", "app"}},
		{Ints: []int64{1007, 1020}, Subject: "code", Owners: []string{"store"}},
	}})
	analysistest.Run(t, analysistest.TestData(), a, pkgs...)
}

// TestNoRulesReportsNothing runs the default analyzer over packages full of
// decisions: off by default means silent.
func TestNoRulesReportsNothing(t *testing.T) {
	r := analysistest.Run(&quiet{T: t}, analysistest.TestData(), oneowner.New(oneowner.Settings{}), "other")
	for _, res := range r {
		if len(res.Diagnostics) != 0 {
			t.Errorf("no rules: %d diagnostics, want none", len(res.Diagnostics))
		}
	}
}

// quiet swallows the unmatched want comments a run with no rules leaves.
type quiet struct{ *testing.T }

func (q *quiet) Errorf(string, ...any) {}

func TestParseAndValidate(t *testing.T) {
	for _, tc := range []struct {
		rules, want string
	}{
		{"type=a.T", "rules[0]: needs owners"},
		{"owners=x", "rules[0]: needs type or ints"},
		{"type=a.T ints=1 subject=code owners=x", "has both type and ints"},
		{"type=T owners=x", `type "T": want pkg/path.Type`},
		{"type=a.T subject=code owners=x", "subject goes with ints"},
		{"ints=1 owners=x", "ints need a subject of one name word"},
		{"ints=1 subject=err_code owners=x", "ints need a subject of one name word"},
		{"type=a.T owners=x/../y", "owners: glob"},
	} {
		r, err := oneowner.Parse(tc.rules)
		if err == nil {
			err = oneowner.Settings{Rules: r}.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want an error containing %q", tc.rules, err, tc.want)
		}
	}
	for _, tc := range []struct{ rules, want string }{
		{"type", "is not key=value"},
		{"ints=x subject=code owners=a", `ints: "x" is not an integer`},
		{"kind=a owners=x", `unknown field "kind"`},
	} {
		if _, err := oneowner.Parse(tc.rules); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Parse(%q) = %v, want an error containing %q", tc.rules, err, tc.want)
		}
	}
	if err := oneowner.Analyzer.Flags.Set("rules", "kind=a"); err == nil {
		t.Error("setting a malformed -rules flag succeeded")
	}
	defer func() {
		if recover() == nil {
			t.Error("New with invalid settings did not panic")
		}
	}()
	oneowner.New(oneowner.Settings{Rules: []oneowner.Rule{{Type: "a.T"}}})
}

func TestRunRejectsInvalidRules(t *testing.T) {
	if err := oneowner.Analyzer.Flags.Set("rules", "type=a.T"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := oneowner.Analyzer.Flags.Set("rules", ""); err != nil {
			t.Error(err)
		}
	})
	if _, err := oneowner.Analyzer.Run(nil); err == nil {
		t.Error("Run with a rule without owners returned no error")
	}
}
