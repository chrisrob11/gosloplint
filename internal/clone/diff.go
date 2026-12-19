package clone

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"strings"
	"unicode"
)

// leaf is a name, literal or opaque node of a run, in the order shape
// reads them: two runs of one shape have their leaves in step.
type leaf struct {
	pos   token.Pos
	text  string
	ident bool
	id    *ast.Ident // the name, when ident
	sel   bool       // the f of x.f, not called: a field
	str   bool       // a string literal
	pkg   bool       // the X of a call x.f(...), which may be a package
	// node is what text spells when that is more than a name or a literal.
	node ast.Node
}

// difference is what two copies differ in: the pairs of leaves that
// differ, each "a\x00b", but fields and the names each copy declares (a
// local renamed), and fields, the pairs of fields that differ.
type difference struct {
	pairs, fields map[string]bool
}

func newDifference() *difference {
	return &difference{pairs: map[string]bool{}, fields: map[string]bool{}}
}

// add records how runs a and b, of one shape, differ.
func (d *difference) add(fset *token.FileSet, a, b Span) {
	la, lb := leaves(fset, a.stmts), leaves(fset, b.stmts)
	if len(la) != len(lb) {
		return
	}
	da, db := declared(a.stmts), declared(b.stmts)
	for k, x := range la {
		y := lb[k]
		if x.text == y.text || x.ident && y.ident && da[x.text] && db[y.text] {
			continue
		}
		key := x.text + "\x00" + y.text
		if x.str && y.str {
			key = middles(x.text, y.text)
		}
		if x.sel || y.sel {
			d.fields[key] = true
			continue
		}
		d.pairs[key] = true
	}
}

// locals are the names fd declares: its receiver, parameters, results and
// variables.
func locals(fd *ast.FuncDecl) map[string]bool {
	out := declared(fd.Body.List)
	for _, l := range []*ast.FieldList{fd.Recv, fd.Type.Params, fd.Type.Results} {
		if l == nil {
			continue
		}
		for _, f := range l.List {
			for _, n := range f.Names {
				out[n.Name] = true
			}
		}
	}
	return out
}

// middles is the pair of what strings a and b hold between the prefix and
// suffix they share: "loading root key" and "loading intermediate key" are
// root and intermediate, as "decoding root key" and "decoding intermediate
// key" are, one word both copies substitute and one parameter. Spaces at
// either end of the middles are dropped, so "skill metadata: %v" and
// "skill metadata not found" both read as metadata against nothing.
func middles(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	j := 0
	for j < len(a)-i && j < len(b)-i && a[len(a)-1-j] == b[len(b)-1-j] {
		j++
	}
	return strings.TrimSpace(a[i:len(a)-j]) + "\x00" + strings.TrimSpace(b[i:len(b)-j])
}

// perTypeLines is the most lines of a run of per-type copies left alone:
// a handler's validate, call and wrap, once per RPC. Longer runs are logic
// a generic helper can share.
const perTypeLines = 10

// typeSubs is, for each parameter or result of fa and fb whose type is
// spelled differently, the pair of what the two type names hold between
// the prefix and suffix they share, squashed: "template" and "" for
// *ListActorTemplatesRequest and *ListActorsRequest.
func typeSubs(fset *token.FileSet, fa, fb *ast.FuncDecl) [][2]string {
	if fa == nil || fb == nil {
		return nil
	}
	ta, tb := sigTypes(fset, fa.Type), sigTypes(fset, fb.Type)
	if len(ta) != len(tb) {
		return nil
	}
	var out [][2]string
	for i := range ta {
		if ta[i] == tb[i] {
			continue
		}
		x, y, _ := strings.Cut(middles(squash(ta[i]), squash(tb[i])), "\x00")
		if x != "" || y != "" {
			out = append(out, [2]string{x, y})
		}
	}
	return out
}

// sigTypes lists the types of ft's parameters and results as written, one
// per name.
func sigTypes(fset *token.FileSet, ft *ast.FuncType) []string {
	var out []string
	for _, fl := range []*ast.FieldList{ft.Params, ft.Results} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for range max(len(f.Names), 1) {
				out = append(out, source(fset, f.Type))
			}
		}
	}
	return out
}

// substitutes reports whether b is a with one of subs substituted, read
// squashed: case, spaces and underscores aside.
func substitutes(subs [][2]string, a, b string) bool {
	a, b = squash(a), squash(b)
	for _, s := range subs {
		if s[0] != "" && strings.ReplaceAll(a, s[0], s[1]) == b || s[1] != "" && strings.ReplaceAll(b, s[1], s[0]) == a {
			return true
		}
	}
	return false
}

// squash lower-cases s and drops its spaces, underscores and dashes.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '_', '-':
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// leaves lists the names, literals and opaque nodes (a composite literal, a
// switch's block of clauses) of stmts, in shape's order.
func leaves(fset *token.FileSet, stmts []ast.Stmt) []leaf {
	var out []leaf
	for _, s := range stmts {
		tables := clauseBlocks(s)
		called, on, sels := map[*ast.Ident]bool{}, map[*ast.Ident]bool{}, map[*ast.Ident]bool{}
		ast.Inspect(s, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.CallExpr:
				if f, ok := x.Fun.(*ast.SelectorExpr); ok {
					called[f.Sel] = true
					if id, ok := f.X.(*ast.Ident); ok {
						on[id] = true
					}
				}
			case *ast.SelectorExpr:
				sels[x.Sel] = true
			}
			return true
		})
		ast.Inspect(s, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.Ident:
				out = append(out, leaf{pos: x.Pos(), text: x.Name, ident: true, id: x, sel: sels[x] && !called[x], pkg: on[x]})
			case *ast.BasicLit:
				out = append(out, leaf{pos: x.Pos(), text: x.Value, str: x.Kind == token.STRING})
			case *ast.CompositeLit:
				out = append(out, leaf{pos: x.Pos(), text: source(fset, x), node: x})
				return false
			case *ast.BlockStmt:
				if tables[x] {
					out = append(out, leaf{pos: x.Pos(), text: source(fset, x), node: x})
					return false
				}
			}
			return true
		})
	}
	return out
}

func source(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n); err != nil {
		return ""
	}
	return b.String()
}

// declared are the names stmts declare: a copy's own locals, which a
// shared function declares once whatever each copy calls them.
func declared(stmts []ast.Stmt) map[string]bool {
	out := map[string]bool{}
	add := func(es ...ast.Expr) {
		for _, e := range es {
			if id, ok := e.(*ast.Ident); ok {
				out[id.Name] = true
			}
		}
	}
	for _, s := range stmts {
		ast.Inspect(s, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.AssignStmt:
				if x.Tok == token.DEFINE {
					add(x.Lhs...)
				}
			case *ast.RangeStmt:
				if x.Tok == token.DEFINE {
					add(x.Key, x.Value)
				}
			case *ast.ValueSpec:
				for _, n := range x.Names {
					add(n)
				}
			case *ast.TypeSpec:
				add(x.Name)
			case *ast.FuncType:
				for _, l := range []*ast.FieldList{x.Params, x.Results} {
					if l == nil {
						continue
					}
					for _, f := range l.List {
						for _, n := range f.Names {
							add(n)
						}
					}
				}
			}
			return true
		})
	}
	return out
}
