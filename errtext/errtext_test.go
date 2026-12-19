package errtext_test

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/errtext"
	"github.com/chrisrob11/gosloplint/internal/ignore"
)

func TestTextMatchesAreReported(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), errtext.Analyzer, "match", "foreign", "bedrock", "awsclient")
}

// TestTextsAnErrorCarriesNameIt: an error type whose Error method spells
// the text is matched with errors.As, a sentinel returned with it with
// errors.Is, and a test for markup is no match of an error at all.
func TestTextsAnErrorCarriesNameIt(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), errtext.Analyzer, "carried")
}

// TestAnotherModuleOfTheRepositoryBuildsItsText: a module replaced by a
// directory is the repository's own, so its wording gets the builder fix.
func TestAnotherModuleOfTheRepositoryBuildsItsText(t *testing.T) {
	analysistest.Run(t, filepath.Join(analysistest.TestData(), "mod"), errtext.Analyzer, "./...")
}

func TestIdentityMatchesSearchesAndFormattersAreClean(t *testing.T) {
	wrapped := ignore.Wrap([]*analysis.Analyzer{errtext.Analyzer}, map[string][]string{"errtext": errtext.Checks}, nil)
	analysistest.Run(t, analysistest.TestData(), wrapped[0], "clean")
}

// sentinels collects the sentinels of each package it runs on.
func sentinels(t *testing.T, pkgs ...string) []errtext.Declared {
	t.Helper()
	var (
		mu   sync.Mutex
		all  []errtext.Declared
		seen = map[string]bool{}
	)
	collect := &analysis.Analyzer{
		Name: "sentinels",
		Doc:  "collects sentinels",
		Run: func(pass *analysis.Pass) (any, error) {
			mu.Lock()
			defer mu.Unlock()
			for _, s := range errtext.Sentinels(pass.Fset, pass.Files, pass.TypesInfo) {
				d := errtext.Declared{Pkg: pass.Pkg.Path(), Sentinel: s}
				if !seen[d.Qualified()] {
					seen[d.Qualified()] = true
					all = append(all, d)
				}
			}
			return nil, nil
		},
	}
	// A package with tests runs twice, once with them; its sentinels are
	// the same both times, as test files declare none.
	analysistest.Run(t, analysistest.TestData(), collect, pkgs...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Pkg < all[j].Pkg })
	return all
}

func TestSentinelsAreConstantMessagesOfPackageLevelVars(t *testing.T) {
	var got []string
	for _, d := range sentinels(t, "dupa") {
		got = append(got, fmt.Sprintf("%s %t %q", d.Qualified(), d.Exported, d.Message))
	}
	want := []string{
		`dupa.ErrGone true "record gone"`,
		`dupa.errBusy false "busy"`,
		`dupa.ErrFull true "queue full"`,
		`dupa.errA false "one"`,
		`dupa.errB false "two"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Sentinels:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDuplicatesShareAMessageWithAnExportedSentinelElsewhere(t *testing.T) {
	var got []string
	for _, d := range errtext.Duplicates(sentinels(t, "dupa", "dupb", "dupc"), nil, nil) {
		got = append(got, d.Qualified()+": "+d.Text())
	}
	want := []string{
		`dupa.ErrGone: ErrGone has the message "record gone" of dupc.ErrGone: errors.Is against one never matches the other; neither package imports the other, so declare it once in a package both can import, and have each return or wrap that one`,
		`dupb.errGone: errGone has the message "Record gone." of dupa.ErrGone, dupc.ErrGone: errors.Is against one never matches the other; return or wrap it (fmt.Errorf("...: %w", dupa.ErrGone)) instead of declaring a second`,
		`dupb.ErrTimeout: ErrTimeout has the message "timeout" of dupc.ErrTimeout: errors.Is against one never matches the other; neither package imports the other, so declare it once in a package both can import, and have each return or wrap that one`,
		`dupc.ErrTimeout: ErrTimeout has the message "timeout" of dupb.ErrTimeout: errors.Is against one never matches the other; neither package imports the other, so declare it once in a package both can import, and have each return or wrap that one`,
		`dupc.ErrGone: ErrGone has the message "record gone" of dupa.ErrGone: errors.Is against one never matches the other; neither package imports the other, so declare it once in a package both can import, and have each return or wrap that one`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Duplicates:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"Not found.": "not found", "  gone!  ": "gone", "a: ": "a", "": ""} {
		if got := errtext.Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
