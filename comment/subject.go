package comment

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// reach is how much of a comment the lines past its blank line name.
type reach int

const (
	none  reach = iota
	start       // the first word of it that any of the lines name
	most        // two words or more, and more than the lines under the comment
)

// subject is the statements cg, above the paragraph next of l, is about: a
// comment above two ifs that names only what the first uses explains the
// first. It ends at the last step that names a word of cg no step before it
// does; a comment that names nothing below it is about all of next. The
// reach is how much of cg only the lines past the blank line name: the comment
// above a setup is as often about what the setup is for.
func (b body) subject(cg *ast.CommentGroup, l stmtList, next []ast.Stmt) ([]ast.Stmt, reach) {
	used := wordsOf(cg)
	seen := map[string]bool{}
	fresh := func(s ast.Stmt) int {
		n := 0
		for w := range namesOf(s, used) {
			if !seen[w] {
				seen[w] = true
				n++
			}
		}
		return n
	}
	end := 0
	for _, step := range units(next) {
		n := 0
		for _, s := range step {
			n += fresh(s)
		}
		if n > 0 {
			end = slices.Index(next, step[len(step)-1]) + 1
		}
	}
	own := maps.Clone(seen)
	for _, s := range b.section(l, next)[len(next):] {
		fresh(s)
	}
	beyond := none
	later := len(seen) - len(own)
	first := firstIn(cg, seen)
	switch {
	case later >= 2 && later > len(own), later > 0 && !own[first] && repeated(cg, first):
		return next, most
	case later > 0 && !own[first]:
		beyond = start
	}
	if end == 0 || !branches(next[0]) {
		return next, beyond
	}
	return next[:end], beyond
}

// repeated reports whether cg says word three times or more: the comment's
// subject, and not a word it has in common with some line.
func repeated(cg *ast.CommentGroup, word string) bool {
	n := 0
	for _, w := range commentWord.FindAllString(strings.ToLower(cg.Text()), -1) {
		if strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "s") == strings.TrimSuffix(word, "s") {
			n++
		}
	}
	return n >= 3
}

// firstIn is the first word of cg in names.
func firstIn(cg *ast.CommentGroup, names map[string]bool) string {
	for _, w := range commentWord.FindAllString(strings.ToLower(cg.Text()), -1) {
		w = strings.TrimSuffix(w, "'s")
		for _, w := range []string{w, strings.TrimSuffix(w, "s")} {
			if names[w] {
				return w
			}
		}
	}
	return ""
}

// branches reports whether s is a statement with a body of its own, which a
// comment above it explains whole.
func branches(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		return true
	}
	return false
}

// section is the statements of l from the first of next to the next comment
// between statements, or to the end of l.
func (b body) section(l stmtList, next []ast.Stmt) []ast.Stmt {
	from := slices.Index(l.list, next[0])
	for i := from + 1; i < len(l.list); i++ {
		if commentBetween(b.f.Comments, l.list[i-1].End(), l.list[i].Pos()) {
			return l.list[from:i]
		}
	}
	return l.list[from:]
}

// constant is the one package-level number of the package that stmts name as
// a constant, "" for none or several: why it has its value is for its doc to
// say. A string's value is its name, with no reason to give.
func (b body) constant(stmts []ast.Stmt) string {
	name := ""
	for _, s := range stmts {
		several := anyNode(s, func(id *ast.Ident) bool {
			c, ok := b.pass.TypesInfo.Uses[id].(*types.Const)
			if !ok || c.Pkg() != b.pass.Pkg || c.Parent() != c.Pkg().Scope() || !isNumber(c) || inGenerated(b.pass.Fset, c) {
				return false
			}
			other := name != "" && name != c.Name()
			name = c.Name()
			return other
		})
		if several {
			return ""
		}
	}
	return name
}

// isNumber reports whether c is a numeric constant.
func isNumber(c *types.Const) bool {
	t, ok := c.Type().Underlying().(*types.Basic)
	return ok && t.Info()&types.IsNumeric != 0
}

// speaksOf reports whether cg is about what name names: it uses the name, or
// half or more of its words of four letters or more.
func speaksOf(cg *ast.CommentGroup, name string) bool {
	if slices.Contains(goName.FindAllString(cg.Text(), -1), name) {
		return true
	}
	used := wordsOf(cg)
	said, all := 0, 0
	for _, w := range camel.Words(name) {
		if w = strings.ToLower(w); len(w) >= 4 {
			all++
			if used[w] || used[strings.TrimSuffix(w, "s")] {
				said++
			}
		}
	}
	return said > 0 && 2*said >= all
}

// elsewhere is where a part of a long comment above stmts in fn can go, as a
// clause of a message: the doc of the function they call, of the constant
// they use, where the comment speaks of either, or of fn, when the comment is
// long enough (over methodLines) to explain how fn works and not why a line
// is there.
func (b body) elsewhere(cg *ast.CommentGroup, fn ast.Node, stmts []ast.Stmt, last bool) string {
	if callee := b.callee(stmts); callee != "" && speaksOf(cg, callee[strings.LastIndexByte(callee, '.')+1:]) {
		return "; what is true of every call of " + callee + " goes to " + callee + "'s doc comment"
	}
	line := func(p token.Pos) int { return b.pass.Fset.Position(p).Line }
	long := line(cg.End())-line(cg.Pos()) >= methodLines
	if c := b.constant(stmts); long && c != "" && speaksOf(cg, c) {
		return "; why " + c + " has its value goes to " + c + "'s doc comment, and the measurements behind it to a doc page that links"
	}
	d, ok := fn.(*ast.FuncDecl)
	switch {
	case !ok:
		return ""
	case long && !testFunc(d.Name.Name):
		return "; a rule or a method that " + d.Name.Name + " follows from start to end goes to its doc comment"
	case last:
		return "; what a caller of " + d.Name.Name + " needs goes to its doc comment"
	}
	return ""
}

// methodLines is how long a comment above a few lines is when it explains
// more than them: twice the limit of one.
const methodLines = 6

// resultTypes are the results of the function body stmts end, as their types
// are written, "" when it has none: what a function they move into returns.
func (s *shared) resultTypes() string {
	var ft *ast.FuncType
	if fn, ok := s.fn.(*ast.FuncDecl); ok {
		ft = fn.Type
	}
	for _, n := range s.around {
		if lit, ok := n.(*ast.FuncLit); ok {
			ft = lit.Type // visited outermost first
		}
	}
	if ft == nil || ft.Results == nil {
		return ""
	}
	var out []string
	for _, f := range ft.Results.List {
		for range max(1, len(f.Names)) {
			out = append(out, types.ExprString(f.Type))
		}
	}
	return strings.Join(out, ", ")
}

// aboveLocal is the fix for a long comment on a local variable: it is about
// the lines the variable is for, not about what one value holds.
func (b body) aboveLocal(cg *ast.CommentGroup) string {
	out := "it sits above a local variable: trim it to the why of the lines that use it, the constraint or invariant they keep, " +
		"and cut what narrates them"
	if d, ok := b.holding(cg).(*ast.FuncDecl); ok && !testFunc(d.Name.Name) {
		out += "; a rule or a method that " + d.Name.Name + " follows from start to end goes to its doc comment"
	}
	return out
}
