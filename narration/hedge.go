package narration

import (
	"go/ast"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// hedgePhrases are the wordings of a comment that admits the code is not the
// real thing. A bare "placeholder" is not one: it is a domain term.
var hedgePhrases = regexp.MustCompile(`(?i)\b(for now(?:\b[^(]|$)|for simplicity|simplified version|in a real implementation|in production,? you(?:'d| would| should)|placeholder implementation|not yet implemented)`)

// forNowSettled matches a sentence that says why a "for now" holds or what
// ends it: a reason, a condition, or an issue or link that tracks it.
var forNowSettled = regexp.MustCompile(`(?i)\b(?:because|since|until|unless|till|so that|in order to|as long as|while|pending|blocked (?:on|by)|once|as (?:it|they|this|that|there|we|the))\b|, so\b|#\d+|https?://|\bissues?\b|\bsee\b`)

// hedge reports each comment block of f holding a hedge phrase, at the line
// the phrase starts on, once per block. A "for now" whose sentence gives
// its reason or its end is not one.
func hedge(pass *analysis.Pass, f *ast.File) {
	for _, cg := range f.Comments {
		lines := prose(f, cg)
		text, starts := joinProse(lines, false)
		match := unquoted(text)
		for _, m := range hedgePhrases.FindAllStringSubmatchIndex(match, -1) {
			phrase := strings.TrimRight(text[m[2]:m[3]], " .,;:)!?'")
			forNow := strings.EqualFold(phrase, "for now")
			if forNow && forNowSettled.MatchString(sentenceAt(match, m[2])) {
				continue
			}
			msg := `" hedges: write the code the comment promises, or say what it does and why it stops there`
			if forNow {
				msg = `" promises a change without saying when: name what ends it (until X, or the issue that tracks it), or delete it`
			}
			pass.Report(analysis.Diagnostic{Pos: lines[lineAt(starts, m[2])].pos, Category: Hedge, Message: Hedge + `: "` + phrase + msg})
			break
		}
	}
}
