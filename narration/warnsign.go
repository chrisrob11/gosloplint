package narration

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// unit is the span of source whose warning markers are counted together,
// and its name for a message.
type unit struct {
	start, end token.Pos
	name       string
}

// contains reports whether cg lies inside u.
func (u unit) contains(cg *ast.CommentGroup) bool { return u.start <= cg.Pos() && cg.End() <= u.end }

// mark is one warning marker counted in a unit.
type mark struct {
	pos  token.Pos
	text string
}

// strong reports whether m says a reader must not miss something, as a
// note (NOTE:, NB:) does not.
func (m mark) strong() bool {
	return !strings.EqualFold(m.text, "NOTE:") && m.text != "NB:"
}

// warnsign reports, in each unit holding more than one warning marker,
// every marker but its first strong one (else its first). A unit is the
// innermost of: a top-level declaration with its doc; one spec of a
// grouped declaration, one struct field or interface method, with its doc
// and line comment; one element of a composite literal (tableRows); else
// the block itself. A block counts once however many of its paragraphs
// open with a marker; a second marker in one paragraph counts again.
func warnsign(pass *analysis.Pass, f *ast.File) {
	marks := map[unit][]mark{}
	var units []unit
	rows := tableRows(pass.Fset, f)
	for _, cg := range f.Comments {
		u := rowOf(pass.Fset, rows, cg, unitOf(f, cg))
		counted, inPara := false, 0
		for _, l := range prose(f, cg) {
			if strings.TrimSpace(l.text) == "" {
				inPara = 0
				continue
			}
			m := marker(l.text)
			if m == "" {
				continue
			}
			if inPara++; counted && inPara == 1 {
				continue
			}
			counted = true
			if len(marks[u]) == 0 {
				units = append(units, u)
			}
			marks[u] = append(marks[u], mark{l.pos, m})
		}
	}
	for _, u := range units {
		ms := marks[u]
		if len(ms) < 2 {
			continue
		}
		kept := ms[0]
		for _, m := range ms {
			if m.strong() {
				kept = m
				break
			}
		}
		for _, m := range ms {
			if m == kept {
				continue
			}
			pass.Report(analysis.Diagnostic{Pos: m.pos, Category: Warnsign,
				Message: fmt.Sprintf("%s: %q is one of %d warning markers in %s: a marker on every comment marks none; keep only %q "+
					"at line %d, on the one comment a reader must not miss, and make this one a plain sentence that says what goes wrong",
					Warnsign, m.text, len(ms), u.name, kept.text, pass.Fset.Position(kept.pos).Line)})
		}
	}
}

// tableRows are the elements of f's composite literals, each spanning its
// own lines; a test table's rows are among them.
func tableRows(fset *token.FileSet, f *ast.File) []unit {
	var out []unit
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			for _, e := range lit.Elts {
				out = append(out, unit{e.Pos(), e.End(), "a row at line " + strconv.Itoa(fset.Position(e.Pos()).Line)})
			}
		}
		return true
	})
	return out
}

// rowOf returns the innermost row inside outer holding cg: one whose lines
// cg starts on, or that starts on the line after cg ends; outer if none.
func rowOf(fset *token.FileSet, rows []unit, cg *ast.CommentGroup, outer unit) unit {
	line := func(p token.Pos) int { return fset.Position(p).Line }
	best := outer
	for _, r := range rows {
		first, last := line(r.start), line(r.end)
		holds := first <= line(cg.Pos()) && line(cg.Pos()) <= last || line(cg.End())+1 == first
		if holds && outer.start <= r.start && r.end <= outer.end && (best == outer || last-first < line(best.end)-line(best.start)) {
			best = r
		}
	}
	return best
}

// unitOf returns the innermost unit holding cg.
func unitOf(f *ast.File, cg *ast.CommentGroup) unit {
	for _, d := range f.Decls {
		u := unit{declStart(d), d.End(), declName(d)}
		if !u.contains(cg) {
			continue
		}
		g, ok := d.(*ast.GenDecl)
		if !ok {
			return u
		}
		for _, s := range g.Specs {
			su := u
			if g.Lparen.IsValid() {
				su = specUnit(s)
			}
			if !su.contains(cg) {
				continue
			}
			if ts, ok := s.(*ast.TypeSpec); ok {
				return fieldUnit(ts.Name.Name, ts.Type, cg, su)
			}
			return su
		}
		if g.Lparen.IsValid() {
			u.name = "this " + g.Tok.String() + " group"
		}
		return u
	}
	return unit{cg.Pos(), cg.End(), "this comment block"}
}

// specUnit is one spec of a grouped declaration.
func specUnit(s ast.Spec) unit {
	switch s := s.(type) {
	case *ast.TypeSpec:
		return unit{docStart(s.Doc, s.Pos()), lineEnd(s.Comment, s.End()), s.Name.Name}
	case *ast.ValueSpec:
		return unit{docStart(s.Doc, s.Pos()), lineEnd(s.Comment, s.End()), s.Names[0].Name}
	}
	return unit{s.Pos(), s.End(), "this spec"}
}

// fieldUnit returns the unit of the innermost struct field or interface
// method of typ holding cg, named owner.Field, or outer if none holds it.
func fieldUnit(owner string, typ ast.Expr, cg *ast.CommentGroup, outer unit) unit {
	var fields *ast.FieldList
	switch t := typ.(type) {
	case *ast.StructType:
		fields = t.Fields
	case *ast.InterfaceType:
		fields = t.Methods
	default:
		return outer
	}
	for _, fd := range fields.List {
		name := "an embedded field"
		if len(fd.Names) > 0 {
			name = fd.Names[0].Name
		}
		fu := unit{docStart(fd.Doc, fd.Pos()), lineEnd(fd.Comment, fd.End()), owner + "." + name}
		if fu.contains(cg) {
			return fieldUnit(fu.name, fd.Type, cg, fu)
		}
	}
	return outer
}

func docStart(doc *ast.CommentGroup, pos token.Pos) token.Pos {
	if doc != nil {
		return doc.Pos()
	}
	return pos
}

func lineEnd(comment *ast.CommentGroup, end token.Pos) token.Pos {
	if comment != nil {
		return comment.End()
	}
	return end
}

// marker returns the warning marker text holds, "" if none: ⚠ anywhere, or
// a marker word and colon opening the line, bold or not.
func marker(text string) string {
	if strings.Contains(text, "⚠") {
		return "⚠"
	}
	t := strings.TrimLeft(text, " \t*_")
	for _, w := range []string{"WARNING", "IMPORTANT", "CRITICAL", "NOTE", "CAUTION", "NB", "Warning", "Important", "Critical", "Note", "Caution"} {
		if rest, ok := strings.CutPrefix(t, w); ok && strings.HasPrefix(strings.TrimLeft(rest, "*_"), ":") {
			return w + ":"
		}
	}
	return ""
}

func declStart(d ast.Decl) token.Pos {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return docStart(d.Doc, d.Pos())
	case *ast.GenDecl:
		return docStart(d.Doc, d.Pos())
	}
	return d.Pos()
}

// declName names d for a message: its func, Type.Method, or first spec.
func declName(d ast.Decl) string {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil && len(d.Recv.List) == 1 {
			t := d.Recv.List[0].Type
			if s, ok := t.(*ast.StarExpr); ok {
				t = s.X
			}
			if id, ok := t.(*ast.Ident); ok {
				return id.Name + "." + d.Name.Name
			}
		}
		return d.Name.Name
	case *ast.GenDecl:
		if len(d.Specs) > 0 {
			switch s := d.Specs[0].(type) {
			case *ast.TypeSpec:
				return s.Name.Name
			case *ast.ValueSpec:
				return s.Names[0].Name
			}
		}
		return "this " + d.Tok.String() + " declaration"
	}
	return "this declaration"
}
