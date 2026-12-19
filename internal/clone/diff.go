package clone

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"strings"
	"unicode"
)

// maxParams is the fewest values two copies may differ in that make a
// shared function's parameter list, rather than the copies, the harder
// read, once there is a parameter for every linesPerParam lines or fewer.
// Field names are not counted: a field is not a value a parameter carries,
// and copies that differ in the fields they touch are still copies.
const (
	maxParams     = 5
	linesPerParam = 3
)

// leaf is a name, literal or opaque node of a run, in the order shape
// reads them: two runs of one shape have their leaves in step.
type leaf struct {
	pos    token.Pos
	text   string
	ident  bool
	called bool // the name of the function a call calls
	field  bool // the X of x.f, f not called: a value whose field is read
	sel    bool // the f of x.f, not called: a field
	str    bool // a string literal
}

// difference is what two copies differ in: the pairs of leaves that
// differ, each "a\x00b", but fields and the names each copy declares (a
// local renamed); called, the pairs that name the function a call calls;
// fields, the pairs of fields that differ; and typed, the fields the runs
// read of a value whose declared type differs between them.
type difference struct {
	pairs, called, fields, typed map[string]bool
}

func newDifference() *difference {
	return &difference{pairs: map[string]bool{}, called: map[string]bool{}, fields: map[string]bool{}, typed: map[string]bool{}}
}

// overTypes reports whether the copies read two fields or more of values of
// two declared types, as an int and a float histogram's builders do: one
// field (a request's URL, after decoding either of two request types) is a
// parameter, more are an interface of getters no one wants.
func (d *difference) overTypes() bool { return len(d.typed) >= 2 }

// add records how runs a and b, of one shape, differ.
func (d *difference) add(fset *token.FileSet, a, b Span) {
	la, lb := leaves(fset, a.stmts), leaves(fset, b.stmts)
	if len(la) != len(lb) {
		return
	}
	da, db := declared(a.stmts), declared(b.stmts)
	ta, tb := typesOf(fset, a), typesOf(fset, b)
	for k, x := range la {
		y := lb[k]
		if x.field && y.field && ta[x.text] != "" && tb[y.text] != "" && ta[x.text] != tb[y.text] {
			// The fields of the chain x.f.g follow x: f, then g.
			for _, f := range la[k+1:] {
				if !f.sel {
					break
				}
				d.typed[f.text] = true
			}
		}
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
		if x.called && y.called {
			d.called[key] = true
		}
	}
}

// place is a line of the later copy where the two differ; said is how, ""
// when the statements there are of two shapes.
type place struct {
	line int
	said string
}

// drift is the note naming what copies a and b, which a shared function must
// be told apart by, spell differently: "" when that is only the names of
// each function's own variables, one for one, which are its arguments.
func drift(a, b run) string {
	if len(a.stmts) != len(b.stmts) {
		return "the copies do not match statement for statement, so diff them first and leave what only one does in that one"
	}
	places := differences(a, b)
	if len(places) == 0 {
		return ""
	}
	where := fmt.Sprintf("line %d", places[0].line)
	if places[0].said != "" {
		where += " (" + places[0].said + ")"
	}
	switch n := len(places) - 1; n {
	case 0:
	case 1:
		where += " and one more place"
	default:
		where += fmt.Sprintf(" and %d more places", n)
	}
	return "the copies differ at " + where + ": take each as a parameter, never one copy's for both"
}

// differences lists where a and b, of as many statements, differ in more
// than each function's own names, each pair of spellings once.
func differences(a, b run) []place {
	la, lb := locals(a.fd), locals(b.fd)
	renamed := map[string]string{}
	seen := map[string]bool{}
	var out []place
	for i := range a.stmts {
		xs, ys := leaves(a.fset, a.stmts[i:i+1]), leaves(b.fset, b.stmts[i:i+1])
		ha, _ := shape(a.stmts[i])
		hb, _ := shape(b.stmts[i])
		if ha != hb || len(xs) != len(ys) {
			out = append(out, place{line: b.line(b.stmts[i].Pos())})
			continue
		}
		for k, x := range xs {
			y := ys[k]
			same := x.text == y.text
			if x.ident && y.ident && !x.sel && !y.sel && la[x.text] && lb[y.text] {
				was, ok := renamed[x.text]
				if !ok {
					renamed[x.text], was = y.text, y.text
				}
				same = was == y.text
			}
			if key := x.text + "\x00" + y.text; !same && !seen[key] {
				seen[key] = true
				out = append(out, place{b.line(y.pos), "`" + brief(y.text) + "` here, `" + brief(x.text) + "` there"})
			}
		}
	}
	return out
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

// params is how many parameters a function both copies call would take:
// one per pair of values they differ in.
func (d *difference) params() int { return len(d.pairs) }

// oneCall returns the names of the functions the copies call, when that one
// call is all they differ in.
func (d *difference) oneCall() (a, b string, ok bool) {
	if d == nil || len(d.pairs) != 1 || len(d.called) != 1 || len(d.fields) > 0 {
		return "", "", false
	}
	for k := range d.called {
		a, b, _ = strings.Cut(k, "\x00")
	}
	return a, b, true
}

// leaves lists the names, literals and opaque nodes (a composite literal, a
// switch's block of clauses) of stmts, in shape's order.
func leaves(fset *token.FileSet, stmts []ast.Stmt) []leaf {
	var out []leaf
	for _, s := range stmts {
		tables := clauseBlocks(s)
		called, fields, sels := map[*ast.Ident]bool{}, map[*ast.Ident]bool{}, map[*ast.Ident]bool{}
		ast.Inspect(s, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.CallExpr:
				switch f := x.Fun.(type) {
				case *ast.Ident:
					called[f] = true
				case *ast.SelectorExpr:
					called[f.Sel] = true
				}
			case *ast.SelectorExpr:
				// A call is seen before its function, so called is set.
				if id, ok := x.X.(*ast.Ident); ok && !called[x.Sel] {
					fields[id] = true
				}
				sels[x.Sel] = true
			}
			return true
		})
		ast.Inspect(s, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.Ident:
				out = append(out, leaf{pos: x.Pos(), text: x.Name, ident: true, called: called[x], field: fields[x], sel: sels[x] && !called[x]})
			case *ast.BasicLit:
				out = append(out, leaf{pos: x.Pos(), text: x.Value, str: x.Kind == token.STRING})
			case *ast.CompositeLit:
				out = append(out, leaf{pos: x.Pos(), text: source(fset, x)})
				return false
			case *ast.BlockStmt:
				if tables[x] {
					out = append(out, leaf{pos: x.Pos(), text: source(fset, x)})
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

// typesOf maps the parameters of s's function, and the variables its body
// declares with a type or a composite literal of one, to that type as
// written, when it is a named type or a pointer to one: two anonymous
// structs a copy declares for itself are not two types a shared function
// must serve. The receiver is left out: one body on two receivers is shared
// by embedding, a fix of its own.
func typesOf(fset *token.FileSet, s Span) map[string]string {
	out := map[string]string{}
	put := func(names []*ast.Ident, t ast.Expr) {
		if !named(t) {
			return
		}
		text := source(fset, t)
		for _, n := range names {
			out[n.Name] = text
		}
	}
	if s.fd == nil {
		return out
	}
	if s.fd.Type.Params != nil {
		for _, f := range s.fd.Type.Params.List {
			put(f.Names, f.Type)
		}
	}
	ast.Inspect(s.fd.Body, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.ValueSpec:
			put(x.Names, x.Type)
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE || len(x.Lhs) != len(x.Rhs) {
				break
			}
			for i, r := range x.Rhs {
				if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
					r = u.X
				}
				if id, ok := x.Lhs[i].(*ast.Ident); ok {
					if lit, ok := r.(*ast.CompositeLit); ok {
						put([]*ast.Ident{id}, lit.Type)
					}
				}
			}
		}
		return true
	})
	return out
}

// named reports whether t is a type name, qualified or not, or a pointer
// to one.
func named(t ast.Expr) bool {
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	switch t := t.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		_, ok := t.X.(*ast.Ident)
		return ok
	}
	return false
}
