package comment

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// minDeadLines is the fewest lines of Go a comment holds to be read as
// commented-out code: a line or two that parses is as often prose.
const minDeadLines = 3

// deadCode is how many lines of cg are commented-out Go, 0 when it is
// prose: a run of minDeadLines lines or more, half the comment or more,
// that parses as statements, declarations or a composite literal's
// elements, holding a bracket or an assignment. The run may start a few
// lines in and end a few lines early, after or before a line of prose
// ("We are not interested in float compression").
func deadCode(cg *ast.CommentGroup) int {
	var lines []string
	for _, c := range cg.List {
		if !strings.HasPrefix(c.Text, "//") {
			return 0
		}
		lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(c.Text, "//"), " "))
	}
	n := len(lines)
	const slack = 3
	for start := 0; start <= min(slack, n); start++ {
		for end := n; end >= max(n-slack, start); end-- {
			if run := end - start; run >= minDeadLines && 2*run >= n && parsesAsGo(lines[start:end]) {
				return run
			}
		}
	}
	return 0
}

// parsesAsGo reports whether lines, joined, are Go: statements of a
// function body, declarations of a file, or elements of a composite
// literal, with at least one bracket or assignment among them.
func parsesAsGo(lines []string) bool {
	text := strings.Join(lines, "\n")
	if !strings.ContainsAny(text, "{}()=") {
		return false
	}
	fset := token.NewFileSet()
	for _, src := range []string{
		"package p\nfunc _() {\n" + text + "\n}\n",
		"package p\n" + text + "\n",
		"package p\nvar _ = []any{\n" + text + "\n}\n",
	} {
		if _, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution); err == nil {
			return true
		}
	}
	return false
}
