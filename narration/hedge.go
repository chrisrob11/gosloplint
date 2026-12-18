package narration

import (
	"go/ast"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// hedgePhrases are the wordings of a comment that admits the code is a
// stand-in for the real thing. A bare "placeholder" is not one: it is a
// domain term.
var hedgePhrases = regexp.MustCompile(`(?i)\b(for simplicity|simplified version|in a real implementation|in production,? you(?:'d| would| should)|placeholder implementation|not yet implemented)`)

// temporaryPhrases are the wordings of a comment that says the code will
// change: "for now", "temporary workaround", "until we migrate".
var temporaryPhrases = regexp.MustCompile(`(?i)\b(for now(?:\b[^(]|$)|temporary (?:workaround|hack|fix|solution|measure|implementation|code|patch|stopgap|shim)|` +
	`temporarily (?:disabled|skipped|hard-?coded|stubbed|removed|commented out|turned off)|this is temporary|` +
	`until we (?:add|implement|support|migrate|fix|switch|move|finish|land|ship|refactor|replace|remove|drop|wire|port|upgrade|rewrite|clean up))`)

// uncertainPhrases are the wordings of a comment that guesses at what the
// code does. A "should" needs this, it, that or which before it: "Cleanup
// should work even if Provision fails" states a requirement.
var uncertainPhrases = regexp.MustCompile(`(?i)\b((?:this|it|that|which)(?: still| also| now)? should (?:work|be fine|be ok(?:ay)?|be safe|be enough|suffice)|` +
	`probably (?:fine|ok(?:ay)?|safe|works?|enough|not needed|unnecessary|redundant|correct|right)|` +
	`i think|i believe|i'm not sure|not sure (?:if|whether|why)|hopefully|seems to work)\b`)

// forNowSettled matches a sentence that says why a "for now" holds or what
// ends it: a reason, a condition, or an issue or link that tracks it.
var forNowSettled = regexp.MustCompile(`(?i)\b(?:because|since|until|unless|till|so that|in order to|as long as|while|pending|blocked (?:on|by)|once|as (?:it|they|this|that|there|we|the))\b|, so\b|#\d+|https?://|\bissues?\b|\bsee\b`)

// tracked matches a sentence naming what tracks a temporary state: an
// issue, a link, or a TODO with an owner.
var tracked = regexp.MustCompile(`(?i)#\d+|https?://|\bissues?\b|\bTODO\(\w+\)`)

// forNowCompany are the words that, in the clause of a "for now", make it
// about the code rather than about a state the program is in.
var forNowCompany = regexp.MustCompile(`(?i)\b(?:we|just|only|simplified|no-?op|no op|todo)\b`)

// hedge reports each comment block of f holding a phrase of a hedge,
// temporary or uncertain check that is on, at the line the phrase starts
// on, once per block and check.
func hedge(pass *analysis.Pass, f *ast.File, s Settings) {
	test := strings.HasSuffix(pass.Fset.Position(f.Package).Filename, "_test.go")
	for _, cg := range f.Comments {
		lines := prose(f, cg)
		text, starts := joinProse(lines, false)
		match := unquoted(text)
		find := func(check string, re *regexp.Regexp, keep func(phrase string, at int) bool, msg string) {
			if !s.enabled(check) {
				return
			}
			for _, m := range re.FindAllStringSubmatchIndex(match, -1) {
				phrase := strings.TrimRight(text[m[2]:m[3]], " .,;:)!?'")
				if keep(phrase, m[2]) {
					pass.Report(analysis.Diagnostic{Pos: lines[lineAt(starts, m[2])].pos, Category: check, Message: check + `: "` + phrase + `" ` + msg})
					return
				}
			}
		}
		find(Hedge, hedgePhrases, func(string, int) bool { return true },
			"hedges: write the code the comment promises, or say what it does and why it stops there")
		find(Temporary, temporaryPhrases, func(p string, at int) bool { return temporary(match, p, at) },
			"marks the code temporary with nothing tracking what ends it: link the issue that removes it, or write "+
				"TODO(owner) naming what ends it; if this is how the code is meant to work, say that plainly")
		find(Uncertain, uncertainPhrases, func(p string, _ int) bool { return !test || !strings.Contains(strings.ToLower(p), "should") },
			"guesses: test the claim, then state it plainly; if it cannot be known, say what is unknown and why")
	}
}

// temporary reports whether phrase, at offset at of text, marks the code
// temporary with nothing tracking it. A "for now" counts only when it opens
// a clause ("For now, ...") or shares one with we, just, only, simplified,
// no-op or TODO, and its sentence gives no reason or end: "another replica
// owns this for now" is the program's state, not the code's.
func temporary(text, phrase string, at int) bool {
	start, end := sentenceBounds(text, at)
	sentence := text[start:end]
	if tracked.MatchString(sentence) {
		return false
	}
	if !strings.EqualFold(phrase, "for now") {
		return true
	}
	if forNowSettled.MatchString(sentence) {
		return false
	}
	before := strings.TrimSpace(text[start:at])
	after := strings.TrimSpace(text[at+len(phrase) : end])
	opens := before == "" || strings.HasSuffix(before, ";") || strings.HasSuffix(before, ":") ||
		strings.HasSuffix(before, "(") || strings.HasSuffix(before, "—") || strings.HasSuffix(before, "–") ||
		strings.HasSuffix(before, ",") && after != "" && !strings.ContainsAny(after[:1], ".!?)")
	return opens || forNowCompany.MatchString(clauseAt(sentence, at-start))
}

// clauseAt is the clause of sentence holding offset at: from the last
// comma, semicolon, colon, parenthesis or dash before it to the next.
func clauseAt(sentence string, at int) string {
	const seps = ",;:()—–"
	start := strings.LastIndexAny(sentence[:at], seps) + 1
	end := len(sentence)
	if i := strings.IndexAny(sentence[at:], seps); i >= 0 {
		end = at + i
	}
	return sentence[start:end]
}
