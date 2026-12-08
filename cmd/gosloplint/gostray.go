package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/cfg"
)

// goStray is the gostray findings of units: a goroutine that sends on an
// unbuffered channel its spawner made, when some return of the spawner
// leaves without receiving from it, so that the send blocks forever.
//
// It is narrow on purpose. The channel is made in the spawner, with no
// buffer, and used nowhere but by plain sends in one goroutine started
// outside a loop, and by receives, ranges and select cases in the
// spawner; a channel passed, stored, closed or sent on in a loop or a
// select is left alone.
func goStray(units []fileUnit) []expFinding {
	var out []expFinding
	for _, u := range units {
		if u.test {
			continue
		}
		ast.Inspect(u.file, func(n ast.Node) bool {
			var body *ast.BlockStmt
			switch f := n.(type) {
			case *ast.FuncDecl:
				body = f.Body
			case *ast.FuncLit:
				body = f.Body
			}
			if body == nil {
				return true
			}
			for _, s := range strays(u.pkg.TypesInfo, body) {
				if f, ok := u.finding(gostrayName, s.goPos, s.msg(u.pkg.Fset)); ok {
					out = append(out, f)
				}
			}
			return true
		})
	}
	return out
}

// stray is one leaking goroutine: the go statement, its channel, and the
// return (or the end of the func) that leaves without receiving.
type stray struct {
	goPos token.Pos
	ch    string
	exit  token.Pos
	never bool // the spawner never receives at all
}

// msg is the finding's message.
func (s stray) msg(fset *token.FileSet) string {
	if s.never {
		return fmt.Sprintf("goroutine sends on unbuffered %s, which its spawner never receives from: it blocks forever", s.ch)
	}
	return fmt.Sprintf("goroutine sends on unbuffered %s, but the return at line %d leaves without receiving it: the goroutine blocks forever", s.ch, fset.Position(s.exit).Line)
}

// chanUses is how one local channel is used in its func.
type chanUses struct {
	goStmt  *ast.GoStmt
	plain   map[*ast.Ident]bool // receives and ranges outside a select
	inCase  map[*ast.Ident]bool // receives that are a select case's comm
	escapes bool
}

// strays is the leaking goroutines of the func with body.
func strays(info *types.Info, body *ast.BlockStmt) []stray {
	made := unbufferedChans(info, body)
	if len(made) == 0 {
		return nil
	}
	uses := map[*types.Var]*chanUses{}
	for v := range made {
		uses[v] = &chanUses{plain: map[*ast.Ident]bool{}, inCase: map[*ast.Ident]bool{}}
	}
	classify(info, body, made, uses)
	var out []stray
	var g *cfg.CFG
	for v, cu := range uses {
		if cu.escapes || cu.goStmt == nil {
			continue
		}
		if len(cu.plain)+len(cu.inCase) == 0 {
			out = append(out, stray{goPos: cu.goStmt.Go, ch: v.Name(), never: true})
			continue
		}
		if g == nil {
			g = cfg.New(body, func(c *ast.CallExpr) bool { return !noReturn(info, c) })
		}
		if exit, ok := leakingExit(info, g, body, cu); ok {
			out = append(out, stray{goPos: cu.goStmt.Go, ch: v.Name(), exit: exit})
		}
	}
	return out
}

// unbufferedChans is the channels body defines with make and no buffer
// (or a constant zero one), outside any func literal of it.
func unbufferedChans(info *types.Info, body *ast.BlockStmt) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	def := func(id *ast.Ident, e ast.Expr) {
		c, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok || len(c.Args) == 0 {
			return
		}
		if b, ok := info.Uses[ident(c.Fun)].(*types.Builtin); !ok || b.Name() != "make" {
			return
		}
		if _, ok := info.TypeOf(c.Args[0]).Underlying().(*types.Chan); !ok {
			return
		}
		if len(c.Args) > 1 {
			tv := info.Types[c.Args[1]]
			if tv.Value == nil || tv.Value.String() != "0" {
				return
			}
		}
		if v, ok := info.Defs[id].(*types.Var); ok {
			out[v] = true
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						def(id, n.Rhs[i])
					}
				}
			}
		case *ast.ValueSpec:
			if len(n.Names) == len(n.Values) {
				for i, id := range n.Names {
					def(id, n.Values[i])
				}
			}
		}
		return true
	})
	return out
}

// classify fills uses from every use of made's channels in body. A
// channel escapes unless it is defined once, sent on by plain sends in a
// single goroutine started outside a loop, and only received from in the
// spawner itself.
func classify(info *types.Info, body *ast.BlockStmt, made map[*types.Var]bool, uses map[*types.Var]*chanUses) {
	var stack []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, _ := info.Uses[id].(*types.Var)
		if !made[v] {
			return true
		}
		cu := uses[v]
		parent := stack[len(stack)-2]
		lit, goStmt, loop := enclosingFunc(stack)
		switch {
		case lit == nil:
			switch recvKind(stack) {
			case "plain":
				cu.plain[id] = true
			case "case":
				cu.inCase[id] = true
			default:
				cu.escapes = true
			}
		case goStmt != nil && !loop && plainSend(parent, id) && (cu.goStmt == nil || cu.goStmt == goStmt):
			cu.goStmt = goStmt
		default:
			cu.escapes = true
		}
		return true
	})
}

// enclosingFunc is the outermost func literal of stack (the ident's
// path), the go statement starting it if one does, and whether a loop or
// a select sits between it and the ident or around the go statement.
func enclosingFunc(stack []ast.Node) (*ast.FuncLit, *ast.GoStmt, bool) {
	for i, n := range stack {
		lit, ok := n.(*ast.FuncLit)
		if !ok {
			continue
		}
		var goStmt *ast.GoStmt
		if i >= 2 {
			if c, ok := stack[i-1].(*ast.CallExpr); ok && c.Fun == lit {
				goStmt, _ = stack[i-2].(*ast.GoStmt)
			}
		}
		loop := false
		for _, m := range stack {
			switch m.(type) {
			case *ast.ForStmt, *ast.RangeStmt, *ast.SelectStmt:
				loop = true
			}
		}
		return lit, goStmt, loop
	}
	return nil, nil, false
}

// plainSend reports whether id is the channel of parent, a send
// statement.
func plainSend(parent ast.Node, id *ast.Ident) bool {
	s, ok := parent.(*ast.SendStmt)
	return ok && s.Chan == id
}

// recvKind is how the spawner uses the channel ending stack: "plain" for
// a receive or range outside a select, "case" for the receive of a select
// case, "" for any other use.
func recvKind(stack []ast.Node) string {
	id := stack[len(stack)-1]
	switch p := stack[len(stack)-2].(type) {
	case *ast.RangeStmt:
		if p.X == id {
			return "plain"
		}
		return ""
	case *ast.UnaryExpr:
		if p.Op != token.ARROW {
			return ""
		}
	default:
		return ""
	}
	for i := len(stack) - 3; i >= 0; i-- {
		if cc, ok := stack[i].(*ast.CommClause); ok {
			if cc.Comm != nil && contains(cc.Comm, id) {
				return "case"
			}
			return "plain"
		}
	}
	return "plain"
}

// contains reports whether n's source range holds m's.
func contains(n, m ast.Node) bool {
	return n.Pos() <= m.Pos() && m.End() <= n.End()
}

// leakingExit is the first return reached from cu's go statement, along
// some path of g, with no receive of the channel on the way: the return
// statement, or body's closing brace when the func runs off its end.
func leakingExit(info *types.Info, g *cfg.CFG, body *ast.BlockStmt, cu *chanUses) (token.Pos, bool) {
	received := func(n ast.Node) bool {
		for id := range cu.plain {
			if contains(n, id) {
				return true
			}
		}
		return false
	}
	caseReceives := func(b *cfg.Block) bool {
		cc, ok := b.Stmt.(*ast.CommClause)
		if !ok || b.Kind != cfg.KindSelectCaseBody {
			return false
		}
		for id := range cu.inCase {
			if contains(cc.Comm, id) {
				return true
			}
		}
		return false
	}
	start, at := (*cfg.Block)(nil), 0
	for _, b := range g.Blocks {
		for i, n := range b.Nodes {
			if n == cu.goStmt {
				start, at = b, i+1
			}
		}
	}
	if start == nil {
		return 0, false
	}
	seen := map[*cfg.Block]bool{}
	var walk func(b *cfg.Block, from int) (token.Pos, bool)
	walk = func(b *cfg.Block, from int) (token.Pos, bool) {
		if from == 0 {
			if seen[b] || caseReceives(b) {
				return 0, false
			}
			seen[b] = true
		}
		for _, n := range b.Nodes[from:] {
			if received(n) {
				return 0, false
			}
		}
		if len(b.Succs) == 0 {
			return exitOf(info, b, body)
		}
		for _, s := range b.Succs {
			if pos, ok := walk(s, 0); ok {
				return pos, true
			}
		}
		return 0, false
	}
	return walk(start, at)
}

// exitOf is where block b, which has no successor, leaves its func: its
// return statement, or body's closing brace when it runs off the end. A
// block ending in a call that does not return (a panic, os.Exit) leaves
// nowhere.
func exitOf(info *types.Info, b *cfg.Block, body *ast.BlockStmt) (token.Pos, bool) {
	if len(b.Nodes) > 0 {
		switch last := b.Nodes[len(b.Nodes)-1].(type) {
		case *ast.ReturnStmt:
			return last.Return, true
		case *ast.ExprStmt:
			if c, ok := last.X.(*ast.CallExpr); ok && noReturn(info, c) {
				return 0, false
			}
		}
	}
	return body.Rbrace, true
}

// noReturn reports whether c never returns: panic, os.Exit,
// runtime.Goexit, or a log Fatal or Panic func or method.
func noReturn(info *types.Info, c *ast.CallExpr) bool {
	if b, ok := info.Uses[ident(c.Fun)].(*types.Builtin); ok {
		return b.Name() == "panic"
	}
	fn, _ := calleeOf(info, c.Fun)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "os":
		return fn.Name() == "Exit"
	case "runtime":
		return fn.Name() == "Goexit"
	case "log":
		switch fn.Name() {
		case "Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln":
			return true
		}
	}
	return false
}

// ident is e as an identifier, or nil.
func ident(e ast.Expr) *ast.Ident {
	id, _ := ast.Unparen(e).(*ast.Ident)
	return id
}
