package narration_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/narration"
)

func TestHistory(t *testing.T) {
	a := narration.New(narration.Settings{Disable: []string{narration.Warnsign}})
	analysistest.Run(t, analysistest.TestData(), a, "history", "tests")
}

func TestWarnsign(t *testing.T) {
	a := narration.New(narration.Settings{Disable: []string{narration.History}})
	analysistest.Run(t, analysistest.TestData(), a, "warnsign")
}

// TestHedge: a stand-in, a temporary state of the code and a guess are
// three checks, each with its own fix; "for now" about the program's state
// is none of them.
func TestHedge(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), narration.Analyzer, "hedge", "staletodo")
}

// TestRestate: an exported name keeps its doc, so its finding asks for
// what the name does not say; an unexported one may drop it.
// The fixture holds no want comments: one would end the one-line doc.
func TestRestate(t *testing.T) {
	const exported = ": an exported name needs a doc, so say what the name does not: what nil or the zero value does, " +
		"the errors it returns, whether it is safe for concurrent use, its side effects"
	var want []string
	for _, name := range []string{"SetRaw", "ResetFailureCount", "Create", "ClearRangeRaw", "GetUserID", "Get"} {
		want = append(want, "restate: the comment restates the name "+name+exported)
	}
	want = append(want, "restate: the comment restates the name clearRaw: say what the name does not, or drop it")
	got := diagnostics(t, narration.Analyzer, "restate")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
	// From etcd: a test needs no doc to say it tests.
	const test = "restate: the comment restates the name TestV3Hash: say what behaviour the test proves and why it matters, " +
		"or drop the comment: a test needs no doc to say it tests"
	if got := diagnostics(t, narration.Analyzer, "restatetest"); !slices.Equal(got, []string{test}) {
		t.Errorf("test findings = %q, want %q", got, []string{test})
	}
}

// TestStandardLibraryForksAreSkipped: a file under go_templates, or whose
// header opens with the Go Authors' copyright, keeps upstream's comments.
func TestStandardLibraryForksAreSkipped(t *testing.T) {
	for _, pkg := range []string{"go_templates/parse", "forked"} {
		if got := diagnostics(t, narration.Analyzer, pkg); len(got) != 0 {
			t.Errorf("%s: %q, want none", pkg, got)
		}
	}
}

func TestNearMissesHeadersDirectivesAndGeneratedFilesAreClean(t *testing.T) {
	for _, pkg := range []string{"nearmiss", "skipped"} {
		if got := diagnostics(t, narration.Analyzer, pkg); len(got) != 0 {
			t.Errorf("%s: %q, want none", pkg, got)
		}
	}
}

func TestDisable(t *testing.T) {
	a := narration.New(narration.Settings{Disable: narration.Checks})
	for _, pkg := range []string{"history", "warnsign", "restate", "hedge", "tests"} {
		if got := diagnostics(t, a, pkg); len(got) != 0 {
			t.Errorf("all disabled, %s: %q", pkg, got)
		}
	}
	f := narration.Analyzer.Flags.Lookup("disable")
	if err := f.Value.Set("history"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Value.Set(""); err != nil {
			t.Error(err)
		}
	})
	got := diagnostics(t, narration.Analyzer, "history")
	if len(got) != 0 {
		t.Errorf("-disable=history: %q, want none", got)
	}
	if got := diagnostics(t, narration.Analyzer, "warnsign"); len(got) != 12 {
		t.Errorf("-disable=history over warnsign: %d findings %q, want 12", len(got), got)
	}
}

func TestBadSettings(t *testing.T) {
	const want = `disable[0]: unknown check "histories" (known: history, warnsign, restate, hedge, temporary, uncertain)`
	s := narration.Settings{Disable: []string{"histories"}}
	if err := s.Validate(); err == nil || err.Error() != want {
		t.Errorf("Validate = %v, want %q", err, want)
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), want) {
			t.Errorf("New panic = %v, want %q", r, want)
		}
	}()
	narration.New(s)
}

// diagnostics runs a over the fixture pkg and returns its messages, without
// matching want comments.
func diagnostics(t *testing.T, a *analysis.Analyzer, pkg string) []string {
	t.Helper()
	var rec recorder
	var out []string
	for _, r := range analysistest.Run(&rec, analysistest.TestData(), a, pkg) {
		if r.Err != nil {
			t.Fatalf("%s: %v", pkg, r.Err)
		}
		for _, d := range r.Diagnostics {
			out = append(out, d.Message)
		}
	}
	return out
}

type recorder []string

func (r *recorder) Errorf(format string, args ...any) {
	*r = append(*r, fmt.Sprintf(format, args...))
}
