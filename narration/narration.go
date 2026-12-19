// Package narration defines an Analyzer that reports comments narrating
// how the code came to be instead of saying what it is.
//
// Checks:
//
//   - history: a comment that tells the story of a change: "this now
//     uses", "was changed to", "we replaced", "previously, it", "after the
//     refactor", "per review", "fixes the bug where", "renamed from",
//     "added in #123". The phrases are anchored as narration, a subject
//     the code is or a change verb, so "the previously stored value",
//     "is no longer held" or "the column was rewritten" is not one. A
//     Deprecated: paragraph is not read, nor a sentence naming a release
//     ("Renamed from Pad in v0.14.0"). One finding per comment block.
//   - warnsign: a second warning marker (⚠, WARNING:, IMPORTANT:,
//     CRITICAL:, CAUTION:, NOTE:, NB:) in one unit: a declaration with its
//     doc and body, or one spec of a grouped declaration, one struct field
//     or interface method, or one row of a composite literal. One marker
//     can say "a reader must not miss this"; a marker on every comment says
//     nothing, so a unit with more is reported once, naming every marker,
//     and the reader keeps the one whose violation breaks something. A
//     block counts once, however many of its paragraphs open with a marker;
//     a stability banner ("This API is EXPERIMENTAL") and a note repeated
//     on parallel arms of one switch are not counted.
//   - restate: a one-line doc comment "// Name verbs ..." whose verb is the
//     name's leading word (SetRaw sets, ResetFailureCount sets) and whose
//     other words are the name's own, or filler such as "the", "relative
//     key", "back to zero": "// SetRaw sets the relative key."
//   - hedge: a comment that admits the code is a stand-in: "for
//     simplicity" naming a corner it cuts, "simplified version", "in a
//     real implementation", "in production you would", "placeholder
//     implementation", "not yet implemented". A bare "placeholder" is not
//     one. A hedge about an unused parameter says to drop it; a stub that
//     can fail and answers success says to make it fail.
//   - temporary: a comment that says the code will change with nothing
//     tracking it: "for now" opening a clause or beside we, just, only,
//     simplified, no-op or TODO; "temporary workaround"; "until we
//     migrate". An issue, a link or a TODO(owner) tracks it. One keeping
//     code for a need to come says to delete it.
//   - uncertain: a comment that guesses: "should work", "probably fine",
//     "I think", "hopefully".
//
// Only comments are read, never string literals. Go directive lines
// (//go:build, //nolint:x, //gosloplint:ignore) are not prose, and a
// comment above the package clause that is not its doc (a license
// header, a build constraint), or any block naming a copyright or an
// SPDX license, is skipped. Generated files are skipped, and so are files
// forking the standard library, whose comments are upstream's. Test files are
// read like any other: the phrases need a change verb, so a test's
// "regression for #123" or "the bug where" is not narration.
package narration

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/header"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// Analyzer reports comments that narrate history, overuse warning markers,
// restate a name, or hedge. Its settings come from the -disable flag; New
// builds one with explicit settings.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns a narration Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("narration.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlags bool) *analysis.Analyzer {
	phrases := historyPhrases()
	a := &analysis.Analyzer{
		Name: "narration",
		Doc:  "narration: report comments that narrate how the code came to be, or hedge, instead of saying what it is\n\nChecks: history (\"now uses\", \"was changed to\", \"per review\", ...), warnsign (a second ⚠, WARNING:, NOTE: ... marker in one declaration), restate (a one-line doc that repeats the name), hedge (\"for simplicity\", \"in a real implementation\", ...), temporary (\"for now\", \"temporary workaround\", ...) and uncertain (\"should work\", \"I think\", ...). -disable turns checks off.",
		URL:  "https://github.com/chrisrob11/gosloplint#narration",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		for _, f := range pass.Files {
			if ast.IsGenerated(f) || forked(pass.Fset, f) {
				continue
			}
			if s.enabled(History) {
				history(pass, f, phrases)
			}
			if s.enabled(Warnsign) {
				warnsign(pass, f)
			}
			if s.enabled(Restate) {
				restate(pass, f)
			}
			hedge(pass, f, *s)
		}
		return nil, nil
	}
	if withFlags {
		a.Flags.Var(listflag.List{Items: &s.Disable}, "disable", "comma-separated checks not to run: "+strings.Join(Checks, ", "))
	}
	return a
}

// forked reports whether f forks the Go standard library: it sits under a
// go_templates directory, or its header opens with the Go Authors'
// copyright. Its comments are upstream's, not its author's to change; a
// file that credits borrowed code ("Portions Copyright The Go Authors") is
// the project's own.
func forked(fset *token.FileSet, f *ast.File) bool {
	if slices.Contains(strings.Split(filepath.ToSlash(fset.Position(f.Package).Filename), "/"), "go_templates") {
		return true
	}
	return len(f.Comments) > 0 && f.Comments[0].Pos() < f.Package && strings.HasPrefix(f.Comments[0].Text(), "Copyright") &&
		strings.Contains(strings.SplitN(f.Comments[0].Text(), "\n", 2)[0], "The Go Authors")
}

// line is one line of a comment block's prose.
type line struct {
	pos  token.Pos
	text string
}

// prose returns the lines of cg a reader reads as prose, without comment
// markers and Go directive lines; nil for a header block.
func prose(f *ast.File, cg *ast.CommentGroup) []line {
	if header.Is(f, cg) {
		return nil
	}
	var out []line
	for _, c := range cg.List {
		if isDirective(c.Text) {
			continue
		}
		if body, ok := strings.CutPrefix(c.Text, "//"); ok {
			out = append(out, line{c.Pos(), body})
			continue
		}
		body := strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
		for _, l := range strings.Split(body, "\n") {
			out = append(out, line{c.Pos(), l})
		}
	}
	return out
}

// isDirective reports whether text is a Go directive comment, //word:rest
// with word lower-case letters and digits and no space after the colon, or
// //nolint and the text after it.
func isDirective(text string) bool {
	body, ok := strings.CutPrefix(text, "//")
	if !ok {
		return false
	}
	if strings.HasPrefix(body, "nolint ") {
		return true
	}
	i := strings.IndexFunc(body, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	return i > 0 && body[i] == ':' && i+1 < len(body) && body[i+1] != ' '
}

// historyPhrases returns the patterns of narration, each matched against
// a comment block's prose joined into one line, case aside. A pattern's
// first group, when it has one, is the phrase a finding quotes.
func historyPhrases() []*regexp.Regexp {
	const (
		noun    = `(?:function|func|method|type|struct|package|code|test|helper|check|logic|implementation|analyzer|handler|wrapper)`
		subject = `(?:this|this ` + noun + `|the ` + noun + `)`
		plural  = `(?:this|these|this ` + noun + `|these ` + noun + `s|the ` + noun + `s?|` + noun + `s? (?:below|above))`
		change  = `(?:changed|switched|updated|converted|renamed|moved|replaced|migrated)`
		edit    = `(?:added|changed|removed|fixed|introduced|moved|renamed|replaced|reverted|updated)`
		rework  = `(?:refactor|refactoring|rewrite|rework)`
		after   = `(?:$|[.,;:)!]| (?:this|it|we|the|that|there|nothing|every|all|each|only|no)\b)`
	)
	patterns := []string{
		`\b` + subject + ` (?:was|were|has been|have been|got) ` + change + ` (?:to|from|into|with|by|here)\b`,
		`\b` + plural + ` (?:was|were|has been|have been|got) (?:refactored|rewritten|reworked)\b`,
		`\b(?:this|this ` + noun + `) (?:now|no longer|used to)\b`,
		`\b(?:we|it) used to (?:be|have|return|call|take|use|live|do|work|panic|read|write|store|keep|log|run|check|need)\b`,
		`\bnow (?:uses|delegates|lives|relies on|goes through)\b`,
		`\b(?:changed|renamed|moved|added|removed|updated|split|inlined|extracted) per (?:code |pr )?review\b`,
		`\bwe (?:replaced|refactored|rewrote|reworked|renamed|switched (?:from|to|over)|used to|changed (?:this|it|the ` + noun + `) to)\b`,
		`(?:^|[.!?;:] )(previously(?:,| (?:this|it|we|the|these|they|that)\b))`,
		`(\b(?:after|before|since|during|in|with) (?:the|this|that|my|our) ` + rework + `)` + after,
		`(?:^|[.!?;:,(] ?|\bas )(per (?:the |a )?(?:code |pr )?review)\b`,
		`\b(?:addressing|addresses|addressed) (?:the |a )?(?:code |pr )?review\b`,
		`\bper (?:the|a) (?:code |pr )?review\b`,
		`\b(?:requested|suggested|asked for) (?:in|during|by) (?:the |a )?(?:code |pr )?review\b`,
		`\breview feedback\b`,
		`\b(?:fix|fixes|fixed) (?:the|a) (?:bug|issue|regression) (?:where|in which|that|when|with)\b`,
		`(?:^|[.!?;:(] ?)(renamed from)\b`,
		`\b(?-i:[A-Z]\w*) (?:was|has been) (renamed from)\b`,
		`(?:^|[.!?;:(] ?|\b(?:this|it|these|they|was|were|been|` + noun + `s?) )(moved here from)\b`,
		`\bformerly (?:called|named|known as)\b`,
		`\b` + edit + ` (?:in|by|for|since|after|with) ` + citation + `\b`,
		citation + `\)?:? ` + edit + `\b`,
		oldCode[len(`(?i)`):],
		`\b(?:added|introduced) to (?:fix|address|work around|resolve)\b`,
	}
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(`(?i)` + p)
	}
	return out
}

// citation is a pull request or issue a phrase cites. A test that cites
// the change that broke what it pins is traceable, not narration.
const citation = `(?:#|\bpr ?#?|\bissue ?#?|\bpull request ?#?)\d+`

// oldCode is the phrase naming a former version of the code, which a
// benchmark uses for the baseline it compares against.
const oldCode = `(?i)\b(?:old|previous|earlier|original) (?:implementation|approach|code path|version of this)\b`
