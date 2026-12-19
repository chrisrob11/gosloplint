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
// that parses as Go and does something (see parsesAsGo). Up to three lines
// of prose may sit against either end of the run ("We are not interested
// in float compression"); prose set off from it by a blank line introduces
// an example or a script kept to be read, which is documentation.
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
	blank := func(i int) bool { return i >= 0 && i < n && strings.TrimSpace(lines[i]) == "" }
	for start := 0; start <= min(slack, n); start++ {
		for end := n; end >= max(n-slack, start); end-- {
			if start > 0 && (blank(start-1) || blank(start)) || end < n && (blank(end) || blank(end-1)) {
				continue
			}
			if run := end - start; run >= minDeadLines && 2*run >= n && parsesAsGo(lines[start:end]) {
				return run
			}
		}
	}
	return 0
}

// parsesAsGo reports whether lines, joined, are Go that does something:
// statements of a function body, declarations of a file, or elements of a
// composite literal, holding a call, an assignment, a function or a
// literal with braces. A bullet list of quoted strings parses too, each a
// negated string, and does nothing.
func parsesAsGo(lines []string) bool {
	text := strings.Join(lines, "\n")
	for _, src := range []string{
		"package p\nfunc _() {\n" + text + "\n}\n",
		"package p\n" + text + "\n",
		"package p\nvar _ = []any{\n" + text + "\n}\n",
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		does := 0
		ast.Inspect(f, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.CallExpr, *ast.AssignStmt, *ast.FuncDecl, *ast.CompositeLit:
				does++
			}
			return true
		})
		// The wrapper is itself a function or a literal in two of the three.
		if strings.Contains(src, "func _() {\n"+text) || strings.Contains(src, "[]any{\n"+text) {
			does--
		}
		return does > 0
	}
	return false
}
