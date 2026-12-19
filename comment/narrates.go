package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// stepWord matches the opening of a comment that names a step: an ordinal
// or sequence word, a step number, or an imperative verb.
var stepWord = regexp.MustCompile(`(?i)^(?:step \d+\b|\d+[a-z]?[.)]|(?:first|then|next|now|finally|lastly|` +
	`add|append|apply|build|calculate|call|check|clean|close|collect|compute|configure|convert|copy|create|decode|` +
	`define|delete|encode|ensure|execute|extract|fetch|filter|find|format|generate|get|handle|increment|initiali[sz]e|` +
	`init|insert|iterate|load|log|loop|make|marshal|merge|open|parse|prepare|print|process|read|register|remove|` +
	`render|reset|resolve|retrieve|return|run|save|send|set|setup|sort|start|stop|store|unmarshal|update|validate|` +
	`verify|wait|write)\b)`)

// why matches the words of a comment that gives a reason, which a step
// comment that narrates does not.
var why = regexp.MustCompile(`(?i)\b(?:because|since|so|otherwise|avoid|prevent|in case|must|never|unless|lest|instead|why|until|before|after)\b`)

// informs matches what a step comment tells a reader that its line may not:
// a contrast, the values accepted, a default, an example.
var informs = regexp.MustCompile(`(?i)\b(?:but|only|even|still|although|though|whether or not|regardless|by default|defaults? to|fallback|fall back|` +
	`either|one of|accepts?|allowed|e\.g|i\.e|needed for|required by|outside|indirectly)\b|\bor (?:"|'|\x60)|https?://|#\d+`)

// minRun is the shortest run of step comments the narrates check reports.
const minRun = 3

// numbered matches a step comment that opens with its number.
var numbered = regexp.MustCompile(`(?i)^(?:step \d+[a-z]?\b|\d+[a-z]?[.)])`)

// narrates reports each run of minRun or more step comments in a row in a
// statement list of f's function bodies, at its first: one-line comments,
// each directly above the statement it names, that say what the next line
// does and not why. One that informs neither counts nor ends a run. In a
// test, numbered steps are a run of their own: each states a rule the test
// checks, reason and all, and they are reported under NarratesTest.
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
		var run, rules []*ast.CommentGroup
		flush := func() {
			if len(run) >= minRun {
				reportRun(pass, s, run)
			}
			run = nil
		}
		for _, cg := range between[l.open] {
			switch {
			case !above(l, cg, line):
				flush()
			case test && isRule(cg):
				flush()
				rules = append(rules, cg)
			case !step(cg):
				flush()
			case !informs.MatchString(cg.Text()):
				run = append(run, cg)
			}
		}
		flush()
		if len(rules) >= minRun {
			reportRules(pass, s, rules, l)
		}
	}
}

// isRule reports whether cg opens with a number and says something, however
// long: a numbered step of a test.
func isRule(cg *ast.CommentGroup) bool {
	text := strings.TrimSpace(strings.TrimPrefix(cg.List[0].Text, "//"))
	return numbered.MatchString(text) && len(strings.Fields(text)) >= 2
}

// reportRun reports a run of comments that narrate.
func reportRun(pass *analysis.Pass, s Settings, run []*ast.CommentGroup) {
	if !s.enabled(Narrates) {
		return
	}
	pass.Report(analysis.Diagnostic{Pos: run[0].Pos(), Category: Narrates, Message: fmt.Sprintf(
		"%s: %d comments in a row narrate each step (%q, ...): the code already says what each step does; "+
			"delete them, keep a comment only where it says why (a constraint, an invariant, an order that matters), "+
			"and give a step that needs a name a function of its own", Narrates, len(run), opening(run[0]))})
}

// reportRules reports the numbered steps of a test body, l. Steps that each
// assert and read nothing an earlier one made are cases, for subtests;
// steps that read it, or change the test's environment (t.Setenv,
// t.Cleanup, t.Chdir, undone when a subtest ends), are one sequence, and
// splitting them would break what the later steps prove. Two steps may
// share state no declaration shows, so the cases' fix says what to keep
// together.
func reportRules(pass *analysis.Pass, s Settings, rules []*ast.CommentGroup, l stmtList) {
	if !s.enabled(NarratesTest) {
		return
	}
	msg := "%s: %d numbered steps in a row (%q, ...) are one sequence, not subtests, as %s: " +
		"drop the numbers, and where the order matters say why in place of a number"
	why := dependence(pass, steps(rules, l))
	args := []any{NarratesTest, len(rules), opening(rules[0]), why}
	if why == "" {
		msg = "%s: %d numbered steps in a row (%q, ...) each state a rule the test checks: make them a table of t.Run subtests, " +
			"or one t.Run each, named for the rule, so a failure names the rule that broke, and drop the numbers; " +
			"keep in one subtest two steps the second of which needs what the first did"
		args = args[:3]
	}
	pass.Report(analysis.Diagnostic{Pos: rules[0].Pos(), Category: NarratesTest, Message: fmt.Sprintf(msg, args...)})
}

// opening is the first line of cg, as a message quotes it.
func opening(cg *ast.CommentGroup) string {
	return strings.TrimSpace(strings.TrimPrefix(cg.List[0].Text, "//"))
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

// dependence says why steps are one sequence, "" when each could be a
// subtest: one reads a variable an earlier one declared, before setting it
// itself, or one made before the steps that an earlier one may have changed
// (see changes); one changes the test's environment; or one asserts nothing.
func dependence(pass *analysis.Pass, steps [][]ast.Stmt) string {
	declared := map[types.Object]bool{}
	changed := map[types.Object]bool{}
	for _, step := range steps {
		if len(step) == 0 {
			continue
		}
		at := pass.Fset.Position(step[0].Pos()).Line
		r := &stepReader{pass: pass, declared: declared, set: map[types.Object]bool{}}
		for _, st := range step {
			ast.Inspect(st, r.visit)
		}
		switch {
		case r.reads != "":
			return fmt.Sprintf("the one at line %d reads %s, which an earlier one made", at, r.reads)
		case r.env != "":
			return fmt.Sprintf("the one at line %d calls t.%s, which a subtest's end would undo", at, r.env)
		case r.shares(step, changed) != "":
			name := r.shares(step, changed)
			return fmt.Sprintf("the one at line %d uses %s, which an earlier one may have changed", at, name)
		case !r.asserts:
			return fmt.Sprintf("the one at line %d checks nothing on its own", at)
		}
		r.changes(step, changed)
		for _, st := range step {
			ast.Inspect(st, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && pass.TypesInfo.Defs[id] != nil {
					declared[pass.TypesInfo.Defs[id]] = true
				}
				return true
			})
		}
	}
	return ""
}

// stepReader reads one step of a test.
type stepReader struct {
	pass          *analysis.Pass
	declared, set map[types.Object]bool // by an earlier step; by this one
	reads, env    string
	asserts       bool
}

// asserting matches the name of a function or method that fails a test.
var asserting = regexp.MustCompile(`^(?:Fatal|Error|Fail)|^(?i:assert|require|check|expect|verify|must|want)(?:[A-Z_]|$)`)

func (r *stepReader) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, e := range n.Rhs {
			ast.Inspect(e, r.visit)
		}
		for _, e := range n.Lhs {
			if id, ok := e.(*ast.Ident); ok && (n.Tok == token.ASSIGN || n.Tok == token.DEFINE) {
				r.set[r.pass.TypesInfo.ObjectOf(id)] = true
				continue
			}
			ast.Inspect(e, r.visit)
		}
		return false
	case *ast.CallExpr:
		switch fun := n.Fun.(type) {
		case *ast.Ident:
			r.asserts = r.asserts || asserting.MatchString(fun.Name)
		case *ast.SelectorExpr:
			name := fun.Sel.Name
			if name == "Setenv" || name == "Cleanup" || name == "Chdir" {
				r.env = name
			}
			id, _ := fun.X.(*ast.Ident)
			r.asserts = r.asserts || asserting.MatchString(name) && (name != "Error" || len(n.Args) > 0) || id != nil && (id.Name == "assert" || id.Name == "require")
		}
	case *ast.Ident:
		if obj := r.pass.TypesInfo.Uses[n]; obj != nil && r.declared[obj] && !r.set[obj] && r.reads == "" {
			r.reads = n.Name
		}
	}
	return true
}

// changes notes the variables step may change: those that share what they
// hold, given to a call, or whose method is called, that returns nothing or
// an error alone, as Apply(ctx, snapshot, patch) does.
func (r *stepReader) changes(step []ast.Stmt, changed map[types.Object]bool) {
	note := func(e ast.Expr) {
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
			e = u.X
		} else if t := r.pass.TypesInfo.TypeOf(e); t == nil || !carries(t) || types.IsInterface(t) || testingType(t) {
			return
		}
		if v, ok := r.pass.TypesInfo.ObjectOf(root(e)).(*types.Var); ok {
			changed[v] = true
		}
	}
	for _, st := range step {
		ast.Inspect(st, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !r.acts(call) {
				return true
			}
			for _, a := range call.Args {
				note(a)
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && r.pass.TypesInfo.Selections[sel] != nil {
				note(sel.X)
			}
			return true
		})
	}
}

// acts reports whether call returns nothing or an error alone, and is of no
// assertion: it is made for what it does.
func (r *stepReader) acts(call *ast.CallExpr) bool {
	fn := typeutil.StaticCallee(r.pass.TypesInfo, call)
	if fn == nil || asserting.MatchString(fn.Name()) || fn.Pkg() != nil && (fn.Pkg().Name() == "assert" || fn.Pkg().Name() == "require") {
		return false
	}
	if takesTesting(fn.Signature()) || fn.Signature().Recv() != nil && testingType(fn.Signature().Recv().Type()) {
		return false
	}
	res := fn.Signature().Results()
	return res.Len() == 0 || res.Len() == 1 && types.Identical(res.At(0).Type(), errorType)
}

// shares is the name of a variable step uses that an earlier step changed,
// and that step does not set anew; "" for none.
func (r *stepReader) shares(step []ast.Stmt, changed map[types.Object]bool) string {
	name := ""
	for _, st := range step {
		ast.Inspect(st, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && name == "" {
				if obj := r.pass.TypesInfo.Uses[id]; obj != nil && changed[obj] && !r.set[obj] {
					name = id.Name
				}
			}
			return name == ""
		})
	}
	return name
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
