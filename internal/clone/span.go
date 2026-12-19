package clone

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
)

// Span is one side of a clone: lines Start to End of declaration Decl, the
// first statement at Pos.
type Span struct {
	File, Decl string
	Pos        token.Pos
	Start, End int
	// fn is the run's function; list is set for minUniform statements or
	// more of one shape.
	fn   token.Pos
	list bool
	// fd is the run's function declaration, stmts its statements, at
	// the index of the first in its block, and block that block's list.
	fd    *ast.FuncDecl
	stmts []ast.Stmt
	at    int
	block []ast.Stmt
	// info is what the type checker says of the run's package, pkg.
	info *types.Info
	pkg  string
}

// sameBlock reports whether s and t are runs of one statement list.
func (s Span) sameBlock(t Span) bool {
	return len(s.block) > 0 && len(t.block) > 0 && &s.block[0] == &t.block[0]
}

// lists reports whether s and t are lists of one function, such as the
// two halves of one list of counters added: data, not copies.
func (s Span) lists(t Span) bool {
	return s.list && t.list && s.fn == t.fn
}

// compare orders spans by file, then line.
func (s Span) compare(t Span) int {
	return cmp.Or(cmp.Compare(s.File, t.File), cmp.Compare(s.Start, t.Start), cmp.Compare(s.End, t.End))
}

// overlaps reports whether s and t share a line of one file.
func (s Span) overlaps(t Span) bool {
	return s.File == t.File && s.Start <= t.End && t.Start <= s.End
}

// widen is the smallest span covering s and t, both in one declaration.
func (s Span) widen(t Span) Span {
	if t.Start < s.Start {
		s.Start, s.Pos = t.Start, t.Pos
	}
	s.End = max(s.End, t.End)
	return s
}
