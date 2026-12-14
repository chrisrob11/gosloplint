// Package decodeindex defines an Analyzer that reports reading a decoded
// value by position, tup[i], when the guard on the decode exits silently.
//
// A decoder such as a tuple Unpack returns a slice whose layout the reader
// assumes: tup[0] is the user, tup[1] the time. The usual guard is
//
//	tup, err := keys.Unpack(k)
//	if err != nil || len(tup) < 2 {
//		continue // a corrupt key: skip it
//	}
//	user := tup[0]
//
// When the layout changes, every value fails the guard, so the loop skips
// all of them and reports success while reading nothing. A loud guard turns
// that into an error the first time it happens.
//
// Reported, in non-test, non-generated files: each index expression x[i]
// whose x is a slice or array assigned from a call to a decoder (the
// -decoders flag: a function or method name, or a qualified pkg/path.Func or
// pkg/path.Type.Method; default Unpack), when an if statement between the
// decode and the read tests the decode's failure (its error != nil, or
// len(x) ==, !=, < or <= a bound, alone or joined with && or ||), does not
// contain the read, and exits silently: its body is continue, break, a bare
// return, or a return of nothing but zero values (nil, 0, "", false, T{}),
// with no call before the exit.
//
// Not reported:
//   - a read with no guard between it and the decode, or only a loud one
//     (any guard that returns a non-nil error or calls a function before
//     leaving makes the read loud);
//   - a read inside the guarded branch (if len(tup) > 1 { tup[1] });
//   - a guard on a different error variable or slice, matched by object,
//     never by name;
//   - slicing (tup[1:]) and ranging over the result.
package decodeindex

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// DefaultDecoders is the default value of the -decoders flag.
const DefaultDecoders = "Unpack"

// Analyzer reports positional reads of a decoded value under a silent guard.
// Its decoders come from the -decoders flag; New builds one with explicit
// settings instead.
var Analyzer = newAnalyzer(&[]string{DefaultDecoders}, true)

// Settings configures an Analyzer built by New.
type Settings struct {
	// Decoders are the functions whose result is decoded data: a bare name
	// matches any function or method of that name, a qualified one
	// (pkg/path.Func, pkg/path.Type.Method) only that one. Empty means
	// DefaultDecoders.
	Decoders []string
}

// New returns a decodeindex Analyzer configured by s rather than by flags.
func New(s Settings) *analysis.Analyzer {
	d := []string{DefaultDecoders}
	if len(s.Decoders) > 0 {
		d = s.Decoders
	}
	return newAnalyzer(&d, false)
}

func newAnalyzer(decoders *[]string, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "decodeindex",
		Doc:  "decodeindex: report tup[i] on a decoded value whose guard exits silently\n\nReports an index into the slice a decoder (-decoders, default Unpack) returned, when the guard on the decode's error or length between them only continues, breaks, or returns zero values: after a layout change every value fails the guard and is skipped without a sign.",
		URL:  "https://github.com/chrisrob11/gosloplint#decodeindex",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		for _, f := range pass.Files {
			if strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go") || ast.IsGenerated(f) {
				continue
			}
			for _, body := range scopes(f) {
				(&scope{pass: pass, decoders: *decoders, body: body}).check()
			}
		}
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(listflag.List{Items: decoders}, "decoders",
			"comma-separated decoders: a function or method name, or pkg/path.Func or pkg/path.Type.Method")
	}
	return a
}

// scopes returns the function bodies to check: each declared function,
// closures included, and each function literal outside one.
func scopes(f *ast.File) []*ast.BlockStmt {
	var out []*ast.BlockStmt
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			if fd.Body != nil {
				out = append(out, fd.Body)
			}
			continue
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				out = append(out, lit.Body)
				return false
			}
			return true
		})
	}
	return out
}

// decode is one assignment of a decoder's result.
type decode struct {
	tup, err *types.Var // err is nil when the error is not bound
	pos      token.Pos
	name     string // the decoder, as the finding names it
}

type scope struct {
	pass     *analysis.Pass
	decoders []string
	body     *ast.BlockStmt
	decodes  []decode
}

func (s *scope) check() {
	ast.Inspect(s.body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			if len(v.Rhs) == 1 {
				s.record(v.Lhs, v.Rhs[0], v.Pos())
			}
		case *ast.ValueSpec:
			if len(v.Values) == 1 {
				lhs := make([]ast.Expr, len(v.Names))
				for i, nm := range v.Names {
					lhs[i] = nm
				}
				s.record(lhs, v.Values[0], v.Pos())
			}
		}
		return true
	})
	if len(s.decodes) == 0 {
		return
	}
	ast.Inspect(s.body, func(n ast.Node) bool {
		if ix, ok := n.(*ast.IndexExpr); ok {
			s.read(ix)
		}
		return true
	})
}

// record notes lhs = rhs when rhs calls a decoder and lhs[0] is a slice or
// array variable.
func (s *scope) record(lhs []ast.Expr, rhs ast.Expr, pos token.Pos) {
	call, ok := ast.Unparen(rhs).(*ast.CallExpr)
	if !ok {
		return
	}
	fn, ok := typeutil.Callee(s.pass.TypesInfo, call).(*types.Func)
	if !ok || !s.isDecoder(fn) {
		return
	}
	tup := s.variable(lhs[0])
	if tup == nil || !indexable(tup.Type()) {
		return
	}
	d := decode{tup: tup, pos: pos, name: fn.Name()}
	if len(lhs) > 1 {
		d.err = s.variable(lhs[1])
	}
	s.decodes = append(s.decodes, d)
}

func (s *scope) isDecoder(fn *types.Func) bool {
	key := funcname.Key(fn)
	for _, d := range s.decoders {
		if d == fn.Name() || d == key {
			return true
		}
	}
	return false
}

// variable is the variable e names, defined or assigned, or nil.
func (s *scope) variable(e ast.Expr) *types.Var {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	if v, ok := s.pass.TypesInfo.Defs[id].(*types.Var); ok {
		return v
	}
	v, _ := s.pass.TypesInfo.Uses[id].(*types.Var)
	return v
}

func indexable(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Slice, *types.Array:
		return true
	}
	return false
}

// read reports ix when it indexes a decoded value under a silent guard.
func (s *scope) read(ix *ast.IndexExpr) {
	id, ok := ast.Unparen(ix.X).(*ast.Ident)
	if !ok {
		return
	}
	v, ok := s.pass.TypesInfo.Uses[id].(*types.Var)
	if !ok {
		return
	}
	var d *decode
	for i := range s.decodes {
		if c := &s.decodes[i]; c.tup == v && c.pos < ix.Pos() && (d == nil || c.pos > d.pos) {
			d = c
		}
	}
	if d == nil {
		return
	}
	guard, exit := s.silentGuard(d, ix)
	if guard == nil {
		return
	}
	s.pass.Reportf(ix.Pos(), "%s indexes what %s decoded, but the guard on line %d exits silently (%s): after a layout change every value fails it and is skipped without a sign. Return an error or log from the guard",
		types.ExprString(ix), d.name, s.pass.Fset.Position(guard.Pos()).Line, exit)
}

// silentGuard returns the guard on d between the decode and ix that exits
// silently, and how, when there is one and no guard there is loud.
func (s *scope) silentGuard(d *decode, ix *ast.IndexExpr) (*ast.IfStmt, string) {
	var silent *ast.IfStmt
	var exit string
	loud := false
	ast.Inspect(s.body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || loud {
			return !loud
		}
		if ifs.Pos() <= d.pos || ifs.End() > ix.Pos() || !s.guards(ifs.Cond, d) {
			return true
		}
		if how, ok := s.silentExit(ifs.Body.List); ok {
			if silent == nil {
				silent, exit = ifs, how
			}
		} else {
			loud = true
		}
		return true
	})
	if loud {
		return nil, ""
	}
	return silent, exit
}

// guards reports whether cond tests d's failure.
func (s *scope) guards(cond ast.Expr, d *decode) bool {
	b, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	switch b.Op {
	case token.LOR, token.LAND:
		return s.guards(b.X, d) || s.guards(b.Y, d)
	case token.NEQ:
		if d.err != nil && (s.is(b.X, d.err) && s.isNil(b.Y) || s.is(b.Y, d.err) && s.isNil(b.X)) {
			return true
		}
	}
	// len(tup) OP n, or n OP len(tup) mirrored: a test that the value is short.
	switch b.Op {
	case token.EQL, token.NEQ:
		return s.isLen(b.X, d.tup) || s.isLen(b.Y, d.tup)
	case token.LSS, token.LEQ:
		return s.isLen(b.X, d.tup)
	case token.GTR, token.GEQ:
		return s.isLen(b.Y, d.tup)
	}
	return false
}

func (s *scope) is(e ast.Expr, v *types.Var) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && s.pass.TypesInfo.Uses[id] == v
}

func (s *scope) isNil(e ast.Expr) bool {
	return s.pass.TypesInfo.Types[e].IsNil()
}

// isLen reports whether e is the builtin len(v).
func (s *scope) isLen(e ast.Expr, v *types.Var) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := s.pass.TypesInfo.Uses[id].(*types.Builtin)
	return ok && b.Name() == "len" && s.is(call.Args[0], v)
}

// silentExit reports whether body only leaves, carrying nothing, and names
// how.
func (s *scope) silentExit(body []ast.Stmt) (string, bool) {
	if len(body) == 0 {
		return "", false
	}
	for _, st := range body[:len(body)-1] {
		if hasCall(st) {
			return "", false
		}
	}
	switch t := body[len(body)-1].(type) {
	case *ast.BranchStmt:
		if t.Tok == token.CONTINUE || t.Tok == token.BREAK {
			return t.Tok.String(), true
		}
	case *ast.ReturnStmt:
		if len(t.Results) == 0 {
			return "return", true
		}
		parts := make([]string, len(t.Results))
		for i, r := range t.Results {
			if !s.isZero(r) {
				return "", false
			}
			parts[i] = types.ExprString(r)
		}
		return "return " + strings.Join(parts, ", "), true
	}
	return "", false
}

// isZero reports whether e is nil, a zero constant, or an empty composite
// literal: a value that carries no information.
func (s *scope) isZero(e ast.Expr) bool {
	e = ast.Unparen(e)
	tv := s.pass.TypesInfo.Types[e]
	switch {
	case tv.IsNil():
		return true
	case tv.Value != nil:
		switch tv.Value.Kind() {
		case constant.Bool:
			return !constant.BoolVal(tv.Value)
		case constant.String:
			return constant.StringVal(tv.Value) == ""
		case constant.Int, constant.Float:
			return constant.Sign(tv.Value) == 0
		}
		return false
	}
	lit, ok := e.(*ast.CompositeLit)
	return ok && len(lit.Elts) == 0
}

func hasCall(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok {
			found = true
		}
		return !found
	})
	return found
}
