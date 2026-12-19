package comment

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

// minDeadLines is the fewest lines of Go a comment holds to be read as
// commented-out code: a line or two that parses is as often prose.
const minDeadLines = 3

// slashed are cg's lines without their slashes, false for a /* */ comment.
func slashed(cg *ast.CommentGroup) ([]string, bool) {
	var lines []string
	for _, c := range cg.List {
		if !strings.HasPrefix(c.Text, "//") {
			return nil, false
		}
		lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(c.Text, "//"), " "))
	}
	return lines, true
}

// deadLines is how many of a comment's lines are commented-out Go, 0 when
// it is prose: a run of minDeadLines lines or more, half the comment or
// more, that parses as Go and does something (see parsesAsGo). Up to three
// lines of prose may sit against either end of the run ("We are not
// interested in float compression"); prose set off from it by a blank line
// introduces an example or a script kept to be read, which is documentation.
func deadLines(lines []string) int {
	n := len(lines)
	if !codeLike(lines) {
		return 0
	}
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

// codeLike reports whether a third of lines end or assign as Go's do, which
// spares the parser most prose.
func codeLike(lines []string) bool {
	n := 0
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" && strings.ContainsAny(l[len(l)-1:], "{}();,") || strings.Contains(l, "=") {
			n++
		}
	}
	return len(lines) >= minDeadLines && 3*n >= len(lines)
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

// deadDoc reports whether a declaration's doc is nothing but commented-out
// functions, bodies and all, left against the declaration: no usage example
// is written so.
func deadDoc(cg *ast.CommentGroup) bool {
	lines, ok := slashed(cg)
	if !ok {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+strings.Join(lines, "\n")+"\n", parser.SkipObjectResolution)
	return err == nil && len(f.Decls) > 0 && !slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
		fn, ok := d.(*ast.FuncDecl)
		return ok && fn.Body == nil
	}) && slices.ContainsFunc(f.Decls, func(d ast.Decl) bool { _, ok := d.(*ast.FuncDecl); return ok })
}

// deadBlock is one stretch of commented-out code: the comments it spans, in
// order, and how many of their lines are code.
type deadBlock struct {
	groups []*ast.CommentGroup
	code   int
}

// deadBlocks finds the commented-out code of f that a reader sees as one
// block, and returns each by its first comment. Comments with nothing but
// blank lines between them are one when they parse together, a function
// with a blank line in its body say; so are those of one statement list, the
// code live between them being what replaced it.
func deadBlocks(fset *token.FileSet, f *ast.File, kinds map[*ast.CommentGroup]Kind, lists []stmtList) map[*ast.CommentGroup]deadBlock {
	var blocks []deadBlock
	loose := func(cg *ast.CommentGroup) bool { return kinds[cg] == KindFile || kinds[cg] == KindInline }
	for i := 0; i < len(f.Comments); i++ {
		cg := f.Comments[i]
		if !loose(cg) {
			if deadDoc(cg) {
				blocks = append(blocks, deadBlock{[]*ast.CommentGroup{cg}, len(cg.List)})
			}
			continue
		}
		run := adjacent(fset, f, i, loose)
		if b := joined(run); b.code > 0 {
			blocks = append(blocks, b)
			i += len(b.groups) - 1
		}
	}
	out := map[*ast.CommentGroup]deadBlock{}
	first := map[token.Pos]*ast.CommentGroup{}
	for _, b := range blocks {
		cg := b.groups[0]
		if l, ok := innermost(lists, cg); ok {
			if head := first[l.open]; head != nil {
				out[head] = deadBlock{append(out[head].groups, b.groups...), out[head].code + b.code}
				continue
			}
			first[l.open] = cg
		}
		out[cg] = b
	}
	return out
}

// maxJoined is the most comments read together as one commented-out block.
const maxJoined = 40

// adjacent are the comments of f from the i'th on with nothing but blank
// lines between one and the next.
func adjacent(fset *token.FileSet, f *ast.File, i int, loose func(*ast.CommentGroup) bool) []*ast.CommentGroup {
	run := f.Comments[i : i+1]
	for j := i + 1; j < len(f.Comments) && len(run) < maxJoined && loose(f.Comments[j]); j++ {
		from, to := f.Comments[j-1].End(), f.Comments[j].Pos()
		if fset.Position(from).Line+2 != fset.Position(to).Line || codeBetween(f, from, to) {
			break
		}
		run = f.Comments[i : j+1]
	}
	return run
}

// codeBetween reports whether a node of f starts or ends from from to to.
func codeBetween(f *ast.File, from, to token.Pos) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil || found || n.End() < from || n.Pos() > to {
			return false
		}
		if _, ok := n.(*ast.CommentGroup); ok {
			return false
		}
		found = from <= n.Pos() && n.Pos() < to || from < n.End() && n.End() <= to
		return !found
	})
	return found
}

// joined is the longest run from run's first comment on that is
// commented-out code when read together; no code if none is.
func joined(run []*ast.CommentGroup) deadBlock {
	for n := len(run); n > 0; n-- {
		var all []string
		for i, cg := range run[:n] {
			lines, ok := slashed(cg)
			if !ok {
				return deadBlock{}
			}
			if i > 0 {
				all = append(all, "")
			}
			all = append(all, lines...)
		}
		if code := deadLines(all); code > 0 {
			// The n-1 blank lines put between the comments are in none of them.
			return deadBlock{run[:n], max(code-(n-1), 1)}
		}
	}
	return deadBlock{}
}

// knownFailure matches the prose of a test case left out because the code
// fails it.
var knownFailure = regexp.MustCompile(`(?i)\b(?:TODO|FIXME|XXX|BUG|known (?:bug|issue|failure|limitation)|flaky|broken|suffers)\b`)

// deadFix says what to do with b: a case a test leaves out because the code
// fails it is the one record of the failure, so it becomes a skipped test;
// any other goes.
func deadFix(fset *token.FileSet, b deadBlock) string {
	prose := ""
	for _, cg := range b.groups {
		for _, c := range cg.List {
			if text := strings.TrimPrefix(c.Text, "//"); !strings.HasPrefix(text, "\t") {
				prose += text + "\n"
			}
		}
	}
	if strings.HasSuffix(fset.Position(b.groups[0].Pos()).Filename, "_test.go") && knownFailure.MatchString(prose) {
		return "it records a case the code fails: restore it as a test that calls t.Skip naming the issue that tracks the failure, " +
			"so the case is compiled and found again; delete it if the failure is fixed"
	}
	return "delete the code (git keeps it), or restore it if it should run; keep only a line saying why, if one is needed"
}
