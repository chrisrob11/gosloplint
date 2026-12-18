// Package reason judges the reason an escape hatch gives: the
// //gosloplint:ignore directive and the comment-ok, dupl-ok and
// emptyskip:ok exemptions each require one, and a reason that would fit any
// finding counts as none.
package reason

import (
	"slices"
	"strings"
	"unicode"
)

// vacuous are the phrases that, alone or together, make a reason that
// would fit any finding, and the fillers between them ("this is", "here").
var vacuous = phrases(
	"false positive", "false positives", "fp", "intentional", "intentionally", "intended", "deliberate",
	"deliberately", "on purpose", "by design", "as designed", "not applicable", "n/a", "ok", "okay", "fine",
	"expected", "ignore", "ignored", "todo", "wip", "legacy", "see above", "not a bug", "known", "known issue",
	"this", "is", "it", "it's", "its", "a", "the", "here", "just",
)

// phrases splits each phrase into the words Vacuous compares.
func phrases(list ...string) [][]string {
	out := make([][]string, len(list))
	for i, p := range list {
		out[i] = words(p)
	}
	return out
}

// words are the runs of letters and digits of s, lower-cased.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Vacuous reports whether reason says nothing about the code it sits on:
// it is made only of phrases such as "false positive", "intentional", "by
// design", "ok" or "todo", with punctuation and fillers ("this is", "here")
// between them. A reason with any other word says something.
func Vacuous(text string) bool {
	w := words(text)
	for len(w) > 0 {
		n := 0
		for _, p := range vacuous {
			if len(p) > n && len(p) <= len(w) && slices.Equal(w[:len(p)], p) {
				n = len(p)
			}
		}
		if n == 0 {
			return false
		}
		w = w[n:]
	}
	return true
}
