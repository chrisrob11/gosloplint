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

// hedge reports each comment block of f holding a hedge phrase, at the line
// the phrase starts on, once per block.
func hedge(pass *analysis.Pass, f *ast.File) {
	for _, cg := range f.Comments {
		lines := prose(f, cg)
		var b strings.Builder
		starts := make([]int, len(lines))
		for i, l := range lines {
			starts[i] = b.Len()
			if words := strings.Fields(l.text); len(words) > 0 {
				b.WriteString(strings.Join(words, " "))
				b.WriteByte(' ')
			}
		}
		m := hedgePhrases.FindStringSubmatchIndex(unquoted(b.String()))
		if m == nil {
			continue
		}
		at := 0
		for i, s := range starts {
			if s <= m[2] {
				at = i
			}
		}
		phrase := strings.TrimRight(b.String()[m[2]:m[3]], " .,;:)!?")
		pass.Report(analysis.Diagnostic{Pos: lines[at].pos, Category: Hedge,
			Message: Hedge + `: "` + phrase + `" hedges: write the code the comment promises, or say what it does and why it stops there`})
	}
}
