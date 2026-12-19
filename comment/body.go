package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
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

// owner is what a function body belongs to: a declared function, or a
// function literal a subtest runs.
type owner struct {
	decl    *ast.FuncDecl
	subtest bool
}

// owners maps the opening brace of each body of f that has an owner to it.
// A subtest is the function literal passed as the second argument of a
// Run method, as t.Run and b.Run take it.
func owners(f *ast.File) map[token.Pos]owner {
	out := map[token.Pos]owner{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Body != nil {
				out[n.Body.Lbrace] = owner{decl: n}
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Run" || len(n.Args) != 2 {
				break
			}
			if lit, ok := n.Args[1].(*ast.FuncLit); ok {
				out[lit.Body.Lbrace] = owner{subtest: true}
			}
		}
		return true
	})
	return out
}

// pastStory matches the words of a comment that recounts how the code came
// to be: "the previous code", "it used to", "this fixes the bug".
var pastStory = regexp.MustCompile(`(?i)\b(?:the (?:previous|old|original|earlier|former) (?:code|implementation|approach|behaviou?r|logic)|` +
	`previously,? (?:we|it|this|the code)|(?:we|it|this|the code) used to|(?:this|it) (?:fixes|fixed) (?:a|the) (?:bug|regression)|` +
	`before (?:this|the) (?:fix|change))\b`)

// fix is the check a long comment in a body falls under and the fix its
// message names.
type fix struct {
	check, fix string
}

// bodyFix is the check and the fix for a long comment, cg, in a function
// body, by where it sits; false where nothing is reported: on a case or
// select clause, closing a block, or above one statement that holds at most
// one of its own (a guard such as `if !ok { return }`), where the comment is
// the why of that line. Above code a function could take, the fix is to
// extract it; elsewhere it is to cut history, to move a comment opening a
// function into its doc, or to trim the comment to its why.
func bodyFix(fset *token.FileSet, f *ast.File, lists []stmtList, owned map[token.Pos]owner, cg *ast.CommentGroup) (fix, bool) {
	l, between := innermost(lists, cg)
	var next []ast.Stmt
	if between {
		next = following(fset, f.Comments, l, cg)
		if len(next) == 0 {
			return fix{}, false
		}
		switch next[0].(type) {
		case *ast.CaseClause, *ast.CommClause:
			return fix{}, false
		}
		if len(next) == 1 && nestedStmts(next[0]) <= 1 {
			return fix{}, false
		}
	}
	if m := pastStory.FindString(strings.Join(strings.Fields(cg.Text()), " ")); m != "" {
		return fix{BodyHistory, fmt.Sprintf("it recounts history (%q): cut the story of the change, which belongs in the commit message, "+
			"and keep the reason the code is written as it is", m)}, true
	}
	if !between {
		return fix{BodyWhy, "it sits inside " + enclosing(f, cg) + ", where there are no statements to extract: trim it to the why " +
			"of the lines it sits on, and move the rest to the doc comment of the declaration that holds it"}, true
	}
	o, top := owned[l.open], !slices.ContainsFunc(l.list, func(s ast.Stmt) bool { return s.Pos() < cg.Pos() })
	switch {
	case top && o.subtest:
		return fix{BodyWhy, "it opens a subtest, whose name already says what it checks: cut what the name says, " +
			"keep the why in a line or two, or move it into the name"}, true
	case top && o.decl != nil && o.decl.Recv == nil && o.decl.Name.Name == "main":
		return fix{BodyDoc, "it opens main: a command's documentation belongs in its package doc, or in the doc of the file it is about; " +
			"move it there and keep main for code"}, true
	case top && o.decl != nil && (o.decl.Doc == nil || next[len(next)-1] == l.list[len(l.list)-1]) && !aboutFirst(cg, next):
		return fix{BodyDoc, fmt.Sprintf("it opens %s and explains the whole function: move what a caller needs into %[1]s's doc comment, "+
			"and cut what narrates the lines below", o.decl.Name.Name)}, true
	}
	if rest := withoutResult(withoutDefers(next)); guard(next[0]) || len(rest) == 1 && !loop(rest[0]) && nestedStmts(rest[0]) <= 2 {
		return fix{BodyWhy, "it sits above one statement, where there is nothing to extract: trim it to the why of that statement, " +
			"the constraint or invariant it keeps, and cut what narrates it"}, true
	}
	extract := "move the lines it explains into a function whose name and doc comment carry it"
	if strings.HasSuffix(fset.Position(cg.Pos()).Filename, "_test.go") {
		extract = "move the lines it explains into a helper, or a t.Run subtest, whose name carries it"
	}
	return fix{Body, "a long explanation above several statements says the code wants a name; " + extract +
		", and cut what narrates the next lines"}, true
}

// aboutFirst reports whether cg, opening a function, is the why of its
// first lines rather than the function's doc: the first statement branches
// on a name the comment uses (the dynamic upstream it explains), or the
// comment orders two reads (first, before, after) whose names, two or more,
// it uses. Moved into the doc it would lose the lines it is about.
func aboutFirst(cg *ast.CommentGroup, next []ast.Stmt) bool {
	text := strings.ToLower(cg.Text())
	used := map[string]bool{}
	for _, w := range commentWord.FindAllString(text, -1) {
		w = strings.TrimSuffix(w, "'s")
		used[w], used[strings.TrimSuffix(w, "s")] = true, true
	}
	var cond ast.Node
	switch s := next[0].(type) {
	case *ast.IfStmt:
		cond = s.Cond
	case *ast.SwitchStmt:
		cond = s.Tag
	}
	if cond != nil && len(namesOf(cond, used)) > 0 {
		return true
	}
	if !orderWord.MatchString(text) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range next[:min(2, len(next))] {
		for w := range namesOf(s, used) {
			seen[w] = true
		}
	}
	return len(seen) >= 2
}

// namesOf is the words of four letters or longer of the names n uses that
// are in used.
func namesOf(n ast.Node, used map[string]bool) map[string]bool {
	out := map[string]bool{}
	if n == nil {
		return out
	}
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			for _, w := range camel.Words(id.Name) {
				if w = strings.ToLower(w); len(w) >= 4 && used[w] {
					out[w] = true
				}
			}
		}
		return true
	})
	return out
}

// commentWord matches a word of a comment, with its possessive.
var commentWord = regexp.MustCompile(`[a-z]+(?:'s)?`)

// orderWord matches a comment saying in what order statements run.
var orderWord = regexp.MustCompile(`\b(?:first|before|after|order)\b`)

// withoutResult drops from stmts, an assignment and a return, the return
// when it uses what the assignment set (err = send(...); return
// sendOutcome(err), err): the comment above them is the why of one
// statement, with nothing to extract.
func withoutResult(stmts []ast.Stmt) []ast.Stmt {
	if len(stmts) != 2 {
		return stmts
	}
	as, ok := stmts[0].(*ast.AssignStmt)
	ret, ok2 := stmts[1].(*ast.ReturnStmt)
	if !ok || !ok2 {
		return stmts
	}
	set := map[string]bool{}
	for _, l := range as.Lhs {
		if id, ok := l.(*ast.Ident); ok {
			set[id.Name] = true
		}
	}
	uses := false
	ast.Inspect(ret, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && set[id.Name] {
			uses = true
		}
		return !uses
	})
	if uses {
		return stmts[:1]
	}
	return stmts
}

// nestedStmts counts the statements s holds, blocks aside: a guard
// `if !ok { return }` holds one, `if err := f(); err != nil { return err }`
// two.
func nestedStmts(s ast.Stmt) int {
	nested := 0
	ast.Inspect(s, func(n ast.Node) bool {
		if _, ok := n.(ast.Stmt); ok && n != s {
			if _, block := n.(*ast.BlockStmt); !block {
				nested++
			}
		}
		return true
	})
	return nested
}

// guard reports whether s is an if with no else whose body is at most two
// statements, the last a return or a branch: `if bad { report(); return }`.
// A comment above a guard is the why of the guard, whatever follows it.
func guard(s ast.Stmt) bool {
	is, ok := s.(*ast.IfStmt)
	if !ok || is.Else != nil || len(is.Body.List) == 0 || len(is.Body.List) > 2 {
		return false
	}
	switch is.Body.List[len(is.Body.List)-1].(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}
	return false
}

// withoutDefers is stmts without its defer statements: a call and the
// defer that undoes it are one step.
func withoutDefers(stmts []ast.Stmt) []ast.Stmt {
	var out []ast.Stmt
	for _, s := range stmts {
		if _, ok := s.(*ast.DeferStmt); !ok {
			out = append(out, s)
		}
	}
	return out
}

// loop reports whether s is a loop or a switch: a unit of code a function
// could take, however short.
func loop(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		return true
	}
	return false
}

// enclosing names what holds cg inside a statement: a composite literal
// (a table, a struct value) or another expression.
func enclosing(f *ast.File, cg *ast.CommentGroup) string {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok && lit.Lbrace < cg.Pos() && cg.End() <= lit.Rbrace {
			found = true
		}
		return !found
	})
	if found {
		return "a composite literal"
	}
	return "an expression"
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

// numbered matches a step comment that opens with its number.
var numbered = regexp.MustCompile(`(?i)^(?:step \d+\b|\d+[.)])`)

// narrates reports each run of minRun or more step comments in a row in a
// statement list of f's function bodies, at its first: one-line comments,
// each directly above the statement it names, that say what the next line
// does and not why. In a test, numbered steps each state a rule the test
// checks, and are reported under NarratesTest.
func narrates(pass *analysis.Pass, f *ast.File, s Settings, lists []stmtList) {
	test := strings.HasSuffix(pass.Fset.Position(f.Package).Filename, "_test.go")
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
				reportRun(pass, s, run, test, l)
			}
			run = nil
		}
	}
}

// reportRun reports a run of step comments of l, under NarratesTest when
// test holds it and its first step is numbered. Subtests fit only steps
// that each stand alone and end in an assertion of their own: steps that
// read what an earlier one made, or change the test's environment
// (t.Setenv, t.Cleanup, t.Chdir, undone when a subtest ends), are one
// sequence, and splitting them would break what the later steps prove.
func reportRun(pass *analysis.Pass, s Settings, run []*ast.CommentGroup, test bool, l stmtList) {
	first := strings.TrimSpace(strings.TrimPrefix(run[0].List[0].Text, "//"))
	check, msg := Narrates, "%s: %d comments in a row narrate each step (%q, ...): the code already says what each step does; "+
		"delete them, keep a comment only where it says why (a constraint, an invariant, an order that matters), "+
		"and give a step that needs a name a function of its own"
	if test && numbered.MatchString(first) {
		check, msg = NarratesTest, "%s: %d numbered steps in a row (%q, ...) each state a rule the test checks: "+
			"make each step a t.Run subtest named for its rule, so a failure names the rule that broke, and drop the numbers"
		if !standAlone(pass, steps(run, l)) {
			msg = "%s: %d numbered steps in a row (%q, ...) build on each other, so they are one sequence, not subtests: " +
				"drop the numbers, and where the order matters say why in place of a number"
		}
	}
	if s.enabled(check) {
		pass.Report(analysis.Diagnostic{Pos: run[0].Pos(), Category: check, Message: fmt.Sprintf(msg, check, len(run), first)})
	}
}

// steps splits l's statements after each comment of run into that step's
// statements: those up to the next step's comment, or the end of l.
func steps(run []*ast.CommentGroup, l stmtList) [][]ast.Stmt {
	out := make([][]ast.Stmt, len(run))
	for i, cg := range run {
		end := l.close
		if i+1 < len(run) {
			end = run[i+1].Pos()
		}
		for _, st := range l.list {
			if st.Pos() > cg.End() && st.Pos() < end {
				out[i] = append(out[i], st)
			}
		}
	}
	return out
}

// standAlone reports whether each step asserts on its own (t.Fatal,
// t.Error, assert., require.), reads nothing an earlier step declared, and
// changes no test environment (t.Setenv, t.Cleanup, t.Chdir).
func standAlone(pass *analysis.Pass, steps [][]ast.Stmt) bool {
	declared := map[types.Object]bool{}
	for _, step := range steps {
		asserts, ok := false, true
		assigned := map[*ast.Ident]bool{}
		for _, st := range step {
			ast.Inspect(st, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if x.Tok == token.ASSIGN {
						for _, lhs := range x.Lhs {
							if id, isID := lhs.(*ast.Ident); isID {
								assigned[id] = true
							}
						}
					}
				case *ast.SelectorExpr:
					switch name := x.Sel.Name; {
					case name == "Setenv" || name == "Cleanup" || name == "Chdir":
						ok = false
					case strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Error") || strings.HasPrefix(name, "Fail"):
						asserts = true
					}
					if id, isID := x.X.(*ast.Ident); isID && (id.Name == "assert" || id.Name == "require") {
						asserts = true
					}
				case *ast.Ident:
					if obj := pass.TypesInfo.Uses[x]; obj != nil && declared[obj] && !assigned[x] {
						ok = false
					}
				}
				return ok
			})
		}
		if !ok || !asserts {
			return false
		}
		for _, st := range step {
			ast.Inspect(st, func(n ast.Node) bool {
				if id, isID := n.(*ast.Ident); isID && pass.TypesInfo.Defs[id] != nil {
					declared[pass.TypesInfo.Defs[id]] = true
				}
				return true
			})
		}
	}
	return true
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
