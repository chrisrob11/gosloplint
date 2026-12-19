package comment_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/comment"
)

// lengthOnly reads block lengths alone: the length fixtures are all comment.
var lengthOnly = comment.New(comment.Settings{Disable: []string{comment.Density}})

func TestLengthByKind(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "kinds", "escape", "blockcomment")
}

// TestBodyNeedsCodeToExtract: a long comment in a body is reported above
// code a function could take, not on a case clause or above one statement.
func TestBodyNeedsCodeToExtract(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "bodies")
}

// TestBodyFixFitsWhereTheCommentSits: a long comment opening a function
// belongs in its doc, or main's in the package doc; one inside a literal,
// above one statement or opening a subtest is trimmed to its why; one that
// recounts history is cut.
func TestBodyFixFitsWhereTheCommentSits(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "bodyfix", "forkscript")
}

// TestNarrates: in a test, numbered steps each state a rule, and become
// subtests rather than being deleted.
func TestNarrates(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "steps")
}

// TestTestDocsAndAnnotations: a test's long doc is told what a test doc
// says, not a contract; swaggo annotation lines are not counted.
func TestTestDocsAndAnnotations(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "testdocs")
}

// TestDisablingACheckDisablesItsCases: body-doc, body-why and body-history
// are cases of body, narrates-test of narrates.
func TestDisablingACheckDisablesItsCases(t *testing.T) {
	a := comment.New(comment.Settings{Disable: []string{comment.Body, comment.Narrates, comment.Density}})
	for _, pkg := range []string{"bodyfix", "forkscript", "steps"} {
		if got := diagnostics(t, a, pkg); len(got) != 0 {
			t.Errorf("body and narrates disabled, %s: %q", pkg, got)
		}
	}
	a = comment.New(comment.Settings{Disable: []string{comment.BodyWhy, comment.Density}})
	for _, d := range diagnostics(t, a, "bodyfix") {
		if strings.HasPrefix(d, comment.BodyWhy+":") {
			t.Errorf("body-why disabled: %q", d)
		}
	}
}

// TestStandardLibraryForksAreSkipped: a file carrying the Go Authors'
// header, or under a go_templates directory, keeps upstream's comments.
func TestStandardLibraryForksAreSkipped(t *testing.T) {
	a := comment.New(comment.Settings{Density: 1, DensityMinLines: 1})
	for _, pkg := range []string{"forked", "go_templates/parse"} {
		if got := diagnostics(t, a, pkg); len(got) != 0 {
			t.Errorf("%s: %q, want none", pkg, got)
		}
	}
}

// TestDensityCountsCommentsInBodiesOnly: an API package whose docs are its
// product is not dense; its bodies hold few comments.
func TestDensityCountsCommentsInBodiesOnly(t *testing.T) {
	if got := diagnostics(t, comment.Analyzer, "apidocs"); len(got) != 0 {
		t.Errorf("apidocs: %q, want none", got)
	}
}

func TestBlocksWithinTheirLimitsAndGeneratedFilesAreClean(t *testing.T) {
	for _, pkg := range []string{"fits", "gen"} {
		if got := diagnostics(t, lengthOnly, pkg); len(got) != 0 {
			t.Errorf("%s: %q, want none", pkg, got)
		}
	}
	for _, pkg := range []string{"gen", "licensed", "sparse", "tiny", "trailing", "withtests"} {
		if got := diagnostics(t, comment.Analyzer, pkg); len(got) != 0 {
			t.Errorf("%s: %q, want none", pkg, got)
		}
	}
}

func TestAnEscapeWithoutAReasonIsReportedAndExemptsNothing(t *testing.T) {
	got := diagnostics(t, lengthOnly, "noreason")
	const long = "length: func comment is 9 lines, limit 8: trim it to the contract: what it changes; cut what restates the name or signature " +
		"or recounts history, move why the body does a thing to the lines that do it, and reference detail to the package doc or a doc page" +
		"; if every line left is contract, make it a list, a line to a rule: the lines that open an item are not counted, " +
		"or exempt the block with //gosloplint:comment-ok <reason>"
	want := []string{
		long,
		"length: //gosloplint:comment-ok needs a reason after it, saying why this block needs the room",
		long,
		`length: //gosloplint:comment-ok "intentional" is no reason, it would fit any comment: say why this block needs the room, or cut it; until then it exempts nothing`,
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestDensityIsReportedOnTheFileWithTheMostComments(t *testing.T) {
	a := comment.New(comment.Settings{Disable: []string{comment.Length}})
	analysistest.Run(t, analysistest.TestData(), a, "dense")
}

func TestDensityCeilingAndMinimumAreSettings(t *testing.T) {
	if got := diagnostics(t, comment.New(comment.Settings{Density: 50}), "dense"); len(got) != 0 {
		t.Errorf("ceiling 50%%: %q, want none", got)
	}
	if got := diagnostics(t, comment.New(comment.Settings{Density: 5, DensityMinLines: 1}), "tiny"); len(got) != 1 {
		t.Errorf("ceiling 5%%, no minimum: %q, want one finding", got)
	}
	if got := diagnostics(t, comment.New(comment.Settings{DensityMinLines: 1000}), "dense"); len(got) != 0 {
		t.Errorf("minimum 1000 lines: %q, want none", got)
	}
}

func TestLimitsAreSettings(t *testing.T) {
	a := comment.New(comment.Settings{Limits: comment.Limits{Func: 9, Inline: 10}, Disable: []string{comment.Density}})
	got := diagnostics(t, a, "blockcomment")
	if len(got) != 0 {
		t.Errorf("inline limit 10: %q, want none", got)
	}
	if got := diagnostics(t, a, "noreason"); len(got) != 2 {
		t.Errorf("func limit 9: %q, want only the missing and the vacuous reason", got)
	}
}

func TestFlags(t *testing.T) {
	setFlag(t, "inline", "10")
	setFlag(t, "disable", "density")
	if got := diagnostics(t, comment.Analyzer, "blockcomment"); len(got) != 0 {
		t.Errorf("-inline=10: %q, want none", got)
	}
	setFlag(t, "disable", "length")
	setFlag(t, "density", "50")
	if got := diagnostics(t, comment.Analyzer, "dense"); len(got) != 0 {
		t.Errorf("-density=50: %q, want none", got)
	}
}

func TestBodyIsItsOwnCheck(t *testing.T) {
	bodyOnly := comment.New(comment.Settings{Disable: []string{comment.Length, comment.Density}})
	if got := diagnostics(t, bodyOnly, "blockcomment"); len(got) != 1 || !strings.HasPrefix(got[0], "body-why: ") {
		t.Errorf("length disabled: %q, want the body finding", got)
	}
	lengthOnly := comment.New(comment.Settings{Disable: []string{comment.Body, comment.Density}})
	if got := diagnostics(t, lengthOnly, "blockcomment"); len(got) != 0 {
		t.Errorf("body disabled: %q, want none", got)
	}
}

// TestEveryFindingHasItsCheckAsCategory: the category is what a baseline
// key and an ignore directive (comment:length) name.
func TestEveryFindingHasItsCheckAsCategory(t *testing.T) {
	var rec recorder
	for _, r := range analysistest.Run(&rec, analysistest.TestData(), comment.Analyzer, "kinds", "dense", "bodies", "steps", "bodyfix", "forkscript") {
		for _, d := range r.Diagnostics {
			want, _, _ := strings.Cut(d.Message, ": ")
			if d.Category != want {
				t.Errorf("%q: category %q, want %q", d.Message, d.Category, want)
			}
		}
	}
}

func TestDisable(t *testing.T) {
	a := comment.New(comment.Settings{Disable: comment.Checks})
	for _, pkg := range []string{"kinds", "dense", "noreason", "bodies", "steps"} {
		if got := diagnostics(t, a, pkg); len(got) != 0 {
			t.Errorf("all disabled, %s: %q", pkg, got)
		}
	}
	a = comment.New(comment.Settings{Disable: []string{comment.Density}})
	if got := diagnostics(t, a, "dense"); len(got) != 0 {
		t.Errorf("density disabled: %q", got)
	}
}

func TestLimitsForFallsBackToTheDefault(t *testing.T) {
	l := comment.Limits{Func: 2}
	for _, k := range comment.Kinds {
		want := comment.DefaultLimits.For(k)
		if k == comment.KindFunc {
			want = 2
		}
		if got := l.For(k); got != want {
			t.Errorf("For(%s) = %d, want %d", k, got, want)
		}
	}
}

func TestBadSettings(t *testing.T) {
	for _, tc := range []struct {
		s    comment.Settings
		want string
	}{
		{comment.Settings{Disable: []string{"lengths"}}, `disable[0]: unknown check "lengths" (known: length, field, inline, body, narrates, density, body-doc, body-why, body-history, narrates-test, dead-code)`},
		{comment.Settings{Limits: comment.Limits{Inline: -1}}, "limits.inline: -1 is negative"},
		{comment.Settings{Density: 101}, "density: 101 is not a percentage from 1 to 100"},
		{comment.Settings{Density: -1}, "density: -1 is not a percentage"},
		{comment.Settings{DensityMinLines: -5}, "density-min-lines: -5 is negative"},
	} {
		err := tc.s.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Validate(%+v) = %v, want %q", tc.s, err, tc.want)
		}
		func() {
			defer func() {
				if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), tc.want) {
					t.Errorf("New(%+v) panic = %v, want %q", tc.s, r, tc.want)
				}
			}()
			comment.New(tc.s)
		}()
	}
}

func setFlag(t *testing.T, name, v string) {
	t.Helper()
	f := comment.Analyzer.Flags.Lookup(name)
	if f == nil {
		t.Fatalf("no flag %s", name)
	}
	old := f.Value.String()
	if err := f.Value.Set(v); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Value.Set(old); err != nil {
			t.Error(err)
		}
	})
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

// TestCommentedOutCodeIsDeadCode: a long comment that is mostly Go is told
// to go, git keeping it, not to be trimmed to its why; one split by blank
// lines is one block, and a test left out because the code fails it is
// restored as a skipped one.
func TestCommentedOutCodeIsDeadCode(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), comment.Analyzer, "deadcode")
}

// TestBodyNamesTheFunctionTheLinesMake: a long comment is told to move its
// lines into a function only where they can go as they stand, and what that
// function takes and returns is named.
func TestBodyNamesTheFunctionTheLinesMake(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "extract")
}

// TestDocFixFitsWhatIsDocumented: the fix for a long doc is in the terms of
// what it documents: a type, a value, a function's signature, a test helper,
// a field by what its doc says, two declarations whose docs ran together.
func TestDocFixFitsWhatIsDocumented(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "docfix")
}

// TestWhatIsNotProseIsNotCounted: blank lines, list openings, code blocks and
// drawings are in no count, up to the limit again.
func TestWhatIsNotProseIsNotCounted(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lengthOnly, "prose")
}
