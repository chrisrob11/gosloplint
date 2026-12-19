package comment

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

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
// to be: "the previous code", "it used to", "this fixes the bug". "The old
// version" is as often a value the code reads, so a version counts only
// with what it did.
var pastStory = regexp.MustCompile(`(?i)\b(?:the (?:previous|old|original|earlier|former) (?:code|implementation|approach|behaviou?r|logic)|` +
	`the (?:previous|earlier|former) version [a-z]+ed|` +
	`previously,? (?:we|it|this|the code)|(?:we|it|this|the code) used to|(?:this|it) (?:fixes|fixed) (?:a|the) (?:bug|regression)|` +
	`before (?:this|the) (?:fix|change))\b`)

// stillSo matches what comes before a pastStory phrase that names a state
// the code still meets: data written before this fix, or the behaviour a
// default preserves.
var stillSo = regexp.MustCompile(`(?i)(?:\b(?:preserv|keep|match|restor|retain)\w*|\b(?:written|created|dispatched|stored|saved|recorded|made|installed|issued|from))\s*$`)

// history is the first phrase of text that recounts history, "" if none.
func history(text string) string {
	for _, at := range pastStory.FindAllStringIndex(text, -1) {
		if !stillSo.MatchString(text[:at[0]]) {
			return text[at[0]:at[1]]
		}
	}
	return ""
}

// fix is the check a long comment in a body falls under and the fix its
// message names.
type fix struct {
	check, fix string
}

// body is a file's function bodies, as bodyFix reads them: its statement
// lists, and which body belongs to what.
type body struct {
	pass  *analysis.Pass
	f     *ast.File
	lists []stmtList
	owned map[token.Pos]owner
}

// fix is the check and the fix for a long comment, cg, in a function body,
// by where it sits; false where nothing is reported: on a case or select
// clause, closing a block, or above one statement that holds at most one of
// its own (a guard such as `if !ok { return }`), where the comment is the
// why of that line. Above code a function could take, the fix is to move
// it; elsewhere it is to cut history, to move a comment opening a function
// into its doc, or to trim the comment to its why.
func (b body) fix(cg *ast.CommentGroup) (fix, bool) {
	l, between := innermost(b.lists, cg)
	var next []ast.Stmt
	if between {
		next = following(b.pass.Fset, b.f.Comments, l, cg)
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
	if m := history(strings.Join(strings.Fields(cg.Text()), " ")); m != "" {
		return fix{BodyHistory, fmt.Sprintf("it recounts history (%q): cut the story of the change, which belongs in the commit message, "+
			"and keep the reason the code is written as it is", m)}, true
	}
	if !between {
		return fix{BodyWhy, "it sits inside " + enclosing(b.f, cg) + ", where there are no statements to extract: trim it to the why " +
			"of the lines it sits on, and move the rest to the doc comment of the declaration that holds it"}, true
	}
	if fx, ok := b.opening(cg, l, next); ok {
		return fx, true
	}
	return b.above(cg, l, next), true
}

// opening is the fix for a comment above every statement of a function's or
// a subtest's body, false for one that is the why of the lines below it.
func (b body) opening(cg *ast.CommentGroup, l stmtList, next []ast.Stmt) (fix, bool) {
	o, owns := b.owned[l.open]
	if !owns || slices.ContainsFunc(l.list, func(s ast.Stmt) bool { return s.Pos() < cg.Pos() }) {
		return fix{}, false
	}
	switch {
	case o.subtest:
		return fix{BodyWhy, "it opens a subtest, whose name already says what it checks: cut what the name says, " +
			"keep the why in a line or two, or move it into the name"}, true
	case o.decl.Recv == nil && o.decl.Name.Name == "main":
		return fix{BodyDoc, "it opens main: a command's documentation belongs in its package doc, or in the doc of the file it is about; " +
			"move it there and keep main for code"}, true
	case (next[len(next)-1] == l.list[len(l.list)-1] || o.decl.Doc == nil && docOf(cg, o.decl)) && !aboutFirst(cg, next) && !b.aboutLines(cg, o.decl, next):
		return fix{BodyDoc, fmt.Sprintf("it opens %s and explains the whole function: move what a caller needs into %[1]s's doc comment, "+
			"and cut what narrates the lines below", o.decl.Name.Name)}, true
	}
	return fix{}, false
}

// docOf reports whether cg, opening fn, reads as fn's doc though fn goes on
// past the lines under it: it opens with fn's name, as a doc comment does, or
// says "this function".
func docOf(cg *ast.CommentGroup, fn *ast.FuncDecl) bool {
	text := cg.Text()
	return strings.HasPrefix(text, fn.Name.Name+" ") || ofThis.MatchString(text)
}

// ofThis matches a comment speaking of the function it sits in.
var ofThis = regexp.MustCompile(`(?i)\bthis (?:func(?:tion)?|method|helper|handler|command|test|benchmark)\b`)

// above is the fix for a comment above next, the statements of l it
// explains: to move them into a function when they can go as they stand
// (see extract), else to trim the comment, saying why there is nothing to
// extract and where else a part of it could go.
func (b body) above(cg *ast.CommentGroup, l stmtList, next []ast.Stmt) fix {
	all := next
	next, beyond := b.subject(cg, l, next)
	steps := units(next)
	alone := len(steps) == 1 || guard(next[0]) || aboutFirstStep(cg, steps)
	if alone {
		if name := closure(steps[0]); name != "" {
			return fix{BodyWhy, "it documents the closure " + name + ", which is already a function: keep what " + name +
				" does and the constraint it keeps, as a doc comment would, and cut what its body shows"}
		}
		if runsSubtests(steps[0]) {
			return fix{BodyWhy, "it sits above subtests, whose names already say what they check: trim it to the why they share, " +
				"and cut what the names say"}
		}
	}
	further := fix{BodyWhy, "it names what the lines past the blank line do too, so a function of those under it alone may not be what it describes: " +
		"trim it to the why, the constraint or invariant the lines keep, and cut what narrates them; " +
		"if it is about the further lines alone, move it above them"}
	if beyond == most {
		return further
	}
	fn := b.holding(cg)
	_, owns := b.owned[l.open]
	owns = owns || b.literal(l)
	ends := owns && next[len(next)-1] == l.list[len(l.list)-1]
	whole := ends && setup(l, next)
	if e, ok := extract(b.pass, fn, next, ends); ok && !whole && (!alone || len(steps) == 1 && !guard(next[0])) {
		if beyond == start && len(e.out) >= 2 {
			return further
		}
		return fix{Body, "a long explanation above a block of code says the block wants a name: " + e.String() +
			", whose name and doc comment carry the why; or, where the block reads well in place, trim the comment to its why, and cut what narrates the lines"}
	}
	msg := "it sits above lines too few, or too tied to the code around them, to be a function: trim it to their why, " +
		"the constraint or invariant they keep, and cut what narrates them"
	if alone {
		msg = "it sits above one statement, where there is nothing to extract: trim it to the why of that statement, " +
			"the constraint or invariant it keeps, and cut what narrates it"
	}
	d, ok := fn.(*ast.FuncDecl)
	return fix{BodyWhy, msg + b.elsewhere(cg, fn, all, ok && ends && l.open == d.Body.Lbrace)}
}

// aboutFirstStep reports whether cg is about the first of steps, an
// assignment or a call, and not all of them: it uses two words or more of
// the names there, and no more of those only the later steps name.
func aboutFirstStep(cg *ast.CommentGroup, steps [][]ast.Stmt) bool {
	switch steps[0][0].(type) {
	case *ast.AssignStmt, *ast.ExprStmt:
	default:
		return false
	}
	used := wordsOf(cg)
	first, rest := map[string]bool{}, map[string]bool{}
	for i, step := range steps {
		for _, s := range step {
			for w := range namesOf(s, used) {
				if i == 0 {
					first[w] = true
				} else if !first[w] {
					rest[w] = true
				}
			}
		}
	}
	return len(first) >= 2 && len(first) >= len(rest)
}

// wordsOf is the lower-case words of cg, each without a possessive and also
// without a plural's s.
func wordsOf(cg *ast.CommentGroup) map[string]bool {
	used := map[string]bool{}
	for _, w := range commentWord.FindAllString(strings.ToLower(cg.Text()), -1) {
		w = strings.TrimSuffix(w, "'s")
		used[w], used[strings.TrimSuffix(w, "s")] = true, true
	}
	return used
}

// holding is the top-level declaration cg sits in.
func (b body) holding(cg *ast.CommentGroup) ast.Node {
	for _, d := range b.f.Decls {
		if d.Pos() <= cg.Pos() && cg.End() <= d.End() {
			return d
		}
	}
	return b.f
}

// literal reports whether l is the body of a function literal.
func (b body) literal(l stmtList) bool {
	return anyNode(b.f, func(lit *ast.FuncLit) bool { return lit.Body.Lbrace == l.open })
}

// setup reports whether the statements of l before next are too few to be a
// function without next: next is then what the function is, and moving it
// into another would leave a hop.
func setup(l stmtList, next []ast.Stmt) bool {
	n := 0
	for _, s := range l.list {
		if s.Pos() < next[0].Pos() {
			n += 1 + nestedStmts(s)
		}
	}
	return n < minExtract
}

// units groups stmts into the steps a reader counts: a call, the if that
// checks what it set, and the defer that undoes it are one.
func units(stmts []ast.Stmt) [][]ast.Stmt {
	var out [][]ast.Stmt
	for _, s := range withoutResult(stmts) {
		if n := len(out); n > 0 {
			switch s := s.(type) {
			case *ast.DeferStmt:
				out[n-1] = append(out[n-1], s)
				continue
			case *ast.IfStmt:
				if as, ok := out[n-1][0].(*ast.AssignStmt); ok && s.Init == nil && s.Else == nil && len(out[n-1]) == 1 && readsWhatItSet(s.Cond, as) {
					out[n-1] = append(out[n-1], s)
					continue
				}
			}
		}
		out = append(out, []ast.Stmt{s})
	}
	return out
}

// closure is the name of the function literal a step assigns, "" if none.
func closure(step []ast.Stmt) string {
	as, ok := step[0].(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return ""
	}
	id, named := as.Lhs[0].(*ast.Ident)
	if _, lit := as.Rhs[0].(*ast.FuncLit); lit && named {
		return id.Name
	}
	return ""
}

// runsSubtests reports whether a step is t.Run calls: one, or a loop whose
// body ends in one.
func runsSubtests(step []ast.Stmt) bool {
	var b *ast.BlockStmt
	switch s := step[0].(type) {
	case *ast.ForStmt:
		b = s.Body
	case *ast.RangeStmt:
		b = s.Body
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		_, lit := call.Args[1].(*ast.FuncLit)
		return ok && lit && sel.Sel.Name == "Run"
	default:
		return false
	}
	return len(b.List) > 0 && runsSubtests(b.List[len(b.List)-1:])
}

// callee is the function of this module that a step opens by calling, as a
// doc comment is written: f or T.m; "" if none, or the standard library's.
func (b body) callee(step []ast.Stmt) string {
	var e ast.Expr
	switch s := step[0].(type) {
	case *ast.ExprStmt:
		e = s.X
	case *ast.AssignStmt:
		e = s.Rhs[0]
	case *ast.IfStmt:
		if as, ok := s.Init.(*ast.AssignStmt); ok {
			e = as.Rhs[0]
		}
	case *ast.ReturnStmt:
		if len(s.Results) > 0 {
			e = s.Results[0]
		}
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return ""
	}
	fn := typeutil.StaticCallee(b.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || !b.ours(fn.Pkg()) || inGenerated(b.pass.Fset, fn) {
		return ""
	}
	if recv := fn.Signature().Recv(); recv != nil {
		t := recv.Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := t.(*types.Named); ok {
			return n.Obj().Name() + "." + fn.Name()
		}
	}
	return fn.Name()
}

// inGenerated reports whether obj is declared in a generated file, where the
// next run of its generator would undo an edit of its doc.
func inGenerated(fset *token.FileSet, obj types.Object) bool {
	f, err := parser.ParseFile(token.NewFileSet(), fset.Position(obj.Pos()).Filename, nil, parser.PackageClauseOnly|parser.ParseComments)
	return err == nil && ast.IsGenerated(f)
}

// ours reports whether pkg is of the module being read, whose docs its
// author can change.
func (b body) ours(pkg *types.Package) bool {
	m := b.pass.Module
	return pkg == b.pass.Pkg || m != nil && m.Path != "" && (pkg.Path() == m.Path || strings.HasPrefix(pkg.Path(), m.Path+"/"))
}

// aboutFirst reports whether cg, opening a function, is the why of its
// first lines rather than the function's doc: the first statement branches
// on a name the comment uses (the dynamic upstream it explains), or the
// comment orders two reads (first, before, after) whose names, two or more,
// it uses. Moved into the doc it would lose the lines it is about.
func aboutFirst(cg *ast.CommentGroup, next []ast.Stmt) bool {
	text := strings.ToLower(cg.Text())
	used := wordsOf(cg)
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

// aboutLines reports whether cg, opening fn, is about lines of fn's body and
// not fn, so that a caller reading it in fn's doc would not know what it
// means: it names a local variable of fn (shutdownCtx), says "this" of what
// the first statement names ("without this clone", above x.Clone()) or of a
// value below (this fixture), or opens with the step the lines take.
func (b body) aboutLines(cg *ast.CommentGroup, fn *ast.FuncDecl, next []ast.Stmt) bool {
	text := strings.TrimSpace(cg.Text())
	words := map[string]bool{}
	for _, w := range goName.FindAllString(text, -1) {
		words[w] = len(camel.Words(w)) > 1
	}
	if anyNode(fn.Body, func(id *ast.Ident) bool {
		_, local := b.pass.TypesInfo.Defs[id].(*types.Var)
		return local && words[id.Name]
	}) {
		return true
	}
	if first := strings.ToLower(strings.Fields(text)[0]); stepWord.MatchString(text) && first != "check" && first != "ensure" && first != "verify" {
		return true
	}
	used := map[string]bool{}
	for _, m := range pointed.FindAllStringSubmatch(text, -1) {
		used[strings.ToLower(m[1])] = true
		if belowNoun.MatchString(m[0]) {
			return true
		}
	}
	return len(namesOf(next[0], used)) > 0
}

// goName matches a word that may be a Go name.
var goName = regexp.MustCompile(`[A-Za-z_]\w*`)

// pointed matches "this" or "these" and the word it points at.
var pointed = regexp.MustCompile(`(?i)\bth(?:is|ese)\s+(?:[a-z-]+ed\s+)?([a-z]+)`)

// belowNoun matches what a "this" opening a comment points at when it is a
// value in the lines below, not the function.
var belowNoun = regexp.MustCompile(`(?i)\b(?:fixture|payload|request|response|manifest|config|snapshot|query|loop|map|slice|channel|goroutine|context|lock|timeout)s?$`)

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
	if readsWhatItSet(ret, as) {
		return stmts[:1]
	}
	return stmts
}

// readsWhatItSet reports whether n uses a name the assignment as sets.
func readsWhatItSet(n ast.Node, as *ast.AssignStmt) bool {
	return anyNode(n, func(id *ast.Ident) bool {
		return slices.ContainsFunc(as.Lhs, func(l ast.Expr) bool {
			set, ok := l.(*ast.Ident)
			return ok && set.Name == id.Name
		})
	})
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
