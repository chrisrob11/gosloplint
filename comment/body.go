package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// stmtList is one list of statements in a function body: a block's, or a
// case or select clause's, from open to close.
type stmtList struct {
	open, close token.Pos
	list        []ast.Stmt
}

// stmtLists are the statement lists of the function bodies of f.
func stmtLists(bodies []*ast.BlockStmt) []stmtList {
	var out []stmtList
	for _, b := range bodies {
		ast.Inspect(b, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BlockStmt:
				out = append(out, stmtList{n.Lbrace, n.Rbrace, n.List})
			case *ast.CaseClause:
				out = append(out, stmtList{n.Colon, n.End(), n.Body})
			case *ast.CommClause:
				out = append(out, stmtList{n.Colon, n.End(), n.Body})
			}
			return true
		})
	}
	return out
}

// innermost is the smallest list holding cg, and whether cg sits between
// its statements rather than inside one.
func innermost(lists []stmtList, cg *ast.CommentGroup) (stmtList, bool) {
	var best stmtList
	found := false
	for _, l := range lists {
		if l.open < cg.Pos() && cg.End() <= l.close && (!found || l.close-l.open < best.close-best.open) {
			best, found = l, true
		}
	}
	if !found {
		return best, false
	}
	for _, s := range best.list {
		if s.Pos() <= cg.Pos() && cg.End() <= s.End() {
			return best, false
		}
	}
	return best, true
}

// following is the paragraph of statements of l below cg: from the first
// after it to the last before a blank line, a comment or the list's end.
func following(fset *token.FileSet, comments []*ast.CommentGroup, l stmtList, cg *ast.CommentGroup) []ast.Stmt {
	line := func(p token.Pos) int { return fset.Position(p).Line }
	var out []ast.Stmt
	for _, s := range l.list {
		if s.Pos() < cg.End() {
			continue
		}
		if len(out) > 0 {
			prev := out[len(out)-1]
			if line(s.Pos()) > line(prev.End())+1 || commentBetween(comments, prev.End(), s.Pos()) {
				break
			}
		}
		out = append(out, s)
	}
	return out
}

func commentBetween(comments []*ast.CommentGroup, from, to token.Pos) bool {
	for _, c := range comments {
		if from < c.Pos() && c.End() <= to {
			return true
		}
	}
	return false
}

// extractable reports whether a long comment in a body sits above code a
// function could take: not on a case or select clause, and above two
// statements or more, or one that holds more than one of its own (a guard
// such as `if !ok { return }` holds one). Above a single statement the
// comment is the why of that line, and there is nothing to extract.
func extractable(fset *token.FileSet, comments []*ast.CommentGroup, lists []stmtList, cg *ast.CommentGroup) bool {
	l, between := innermost(lists, cg)
	if !between {
		return true
	}
	next := following(fset, comments, l, cg)
	if len(next) == 0 {
		return false
	}
	switch next[0].(type) {
	case *ast.CaseClause, *ast.CommClause:
		return false
	}
	if len(next) > 1 {
		return true
	}
	nested := 0
	ast.Inspect(next[0], func(n ast.Node) bool {
		if _, ok := n.(ast.Stmt); ok && n != next[0] {
			if _, block := n.(*ast.BlockStmt); !block {
				nested++
			}
		}
		return true
	})
	return nested > 1
}

// stepWord matches the opening of a comment that names a step: an ordinal
// or sequence word, a step number, or an imperative verb.
var stepWord = regexp.MustCompile(`(?i)^(?:step \d+\b|\d+[.)]|(?:first|then|next|now|finally|lastly|` +
	`add|append|apply|build|calculate|call|check|clean|close|collect|compute|configure|convert|copy|create|decode|` +
	`define|delete|encode|ensure|execute|extract|fetch|filter|find|format|generate|get|handle|increment|initiali[sz]e|` +
	`init|insert|iterate|load|log|loop|make|marshal|merge|open|parse|prepare|print|process|read|register|remove|` +
	`render|reset|resolve|retrieve|return|run|save|send|set|setup|sort|start|stop|store|unmarshal|update|validate|` +
	`verify|wait|write)\b)`)

// why matches the words of a comment that gives a reason, which a step
// comment that narrates does not.
var why = regexp.MustCompile(`(?i)\b(?:because|since|so|otherwise|avoid|prevent|in case|must|never|unless|lest|instead|why|until|before|after)\b`)

// minRun is the shortest run of step comments the narrates check reports.
const minRun = 3

// narrates reports each run of minRun or more step comments in a row in a
// statement list of f's function bodies, at its first: one-line comments,
// each directly above the statement it names, that say what the next line
// does and not why.
func narrates(pass *analysis.Pass, f *ast.File, lists []stmtList) {
	line := func(p token.Pos) int { return pass.Fset.Position(p).Line }
	between := map[token.Pos][]*ast.CommentGroup{}
	for _, cg := range f.Comments {
		if l, ok := innermost(lists, cg); ok && !trailing(pass.Fset, l, cg) {
			between[l.open] = append(between[l.open], cg)
		}
	}
	for _, l := range lists {
		var run []*ast.CommentGroup
		for _, cg := range append(between[l.open], nil) {
			if cg != nil && step(cg) && above(l, cg, line) {
				run = append(run, cg)
				continue
			}
			if len(run) >= minRun {
				pass.Report(analysis.Diagnostic{Pos: run[0].Pos(), Category: Narrates, Message: fmt.Sprintf(
					"%s: %d comments in a row narrate each step (%q, ...): the code already says what each step does; "+
						"delete them, keep a comment only where it says why (a constraint, an invariant, an order that matters), "+
						"and give a step that needs a name a function of its own",
					Narrates, len(run), strings.TrimSpace(strings.TrimPrefix(run[0].List[0].Text, "//")))})
			}
			run = nil
		}
	}
}

// trailing reports whether cg is a line comment after a statement of l.
func trailing(fset *token.FileSet, l stmtList, cg *ast.CommentGroup) bool {
	at := fset.Position(cg.Pos()).Line
	for _, s := range l.list {
		if fset.Position(s.End()).Line == at && s.End() <= cg.Pos() {
			return true
		}
	}
	return false
}

// above reports whether a statement of l starts on the line after cg.
func above(l stmtList, cg *ast.CommentGroup, line func(token.Pos) int) bool {
	for _, s := range l.list {
		if s.Pos() >= cg.End() {
			return line(s.Pos()) == line(cg.End())+1
		}
	}
	return false
}

// step reports whether cg is one line of two words or more that opens
// with a step word and gives no reason.
func step(cg *ast.CommentGroup) bool {
	if len(cg.List) != 1 {
		return false
	}
	body, ok := strings.CutPrefix(cg.List[0].Text, "//")
	if !ok || directive(cg.List[0].Text) {
		return false
	}
	text := strings.TrimSpace(body)
	return len(strings.Fields(text)) >= 2 && stepWord.MatchString(text) && !why.MatchString(text)
}
