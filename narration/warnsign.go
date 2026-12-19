package narration

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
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

// mark is one warning marker counted in a unit: where it is, its marker,
// the switch arm it sits in (zero outside one) and its opening words.
type mark struct {
	pos   token.Pos
	text  string
	arm   arm
	words string
}

// arm is a case of a switch or select: the switch's body, and where the
// clause starts and ends.
type arm struct {
	body, clause, end token.Pos
}

// window is how many lines apart two markers may sit and still be read
// together: markers hundreds of lines apart in one long function each
// warn of their own hazard, and a reader sees one at a time.
const window = 50

// rowLines is the most lines a composite literal's element spans and still
// counts as a row of a table: a longer one (a command literal holding a
// thousand-line Run func) is code, and its markers count in its
// declaration.
const rowLines = 30

// banner matches a marker line that states an API's stability, "NOTE:
// This API is EXPERIMENTAL": a project convention, like Deprecated:, and
// no warning a reader must weigh against the others.
var banner = regexp.MustCompile(`(?i)\b(?:experimental|unstable)\b|\bsubject to change\b`)

// warnsign reports each run of warning markers in one unit, each within
// window lines of the one before, at its second marker, naming every
// marker of the run. A unit is the innermost of a declaration, a spec, a
// field or method, a short composite literal's element, else the block. A
// block counts once, but a second marker in a paragraph counts again. Not
// counted: a stability banner, a note repeated on parallel arms, and a
// marker in a markdown table's row.
func warnsign(pass *analysis.Pass, f *ast.File) {
	marks := map[unit][]mark{}
	var units []unit
	rows, arms := tableRows(pass.Fset, f), switchArms(f)
	for _, cg := range f.Comments {
		u := rowOf(pass.Fset, rows, cg, unitOf(f, cg))
		counted, inPara := false, 0
		table := tableSep.MatchString(cg.Text())
		for _, l := range prose(f, cg) {
			if strings.TrimSpace(l.text) == "" {
				inPara = 0
				continue
			}
			m := marker(l.text)
			if m == "" || banner.MatchString(l.text) || table && strings.Contains(l.text, "|") {
				continue
			}
			if inPara++; counted && inPara == 1 {
				continue
			}
			counted = true
			mk := mark{l.pos, m, armOf(arms, cg), openingWords(l.text, m)}
			if slices.ContainsFunc(marks[u], mk.parallels) {
				continue
			}
			if len(marks[u]) == 0 {
				units = append(units, u)
			}
			marks[u] = append(marks[u], mk)
		}
	}
	line := func(m mark) int { return pass.Fset.Position(m.pos).Line }
	for _, u := range units {
		for _, ms := range runs(marks[u], line) {
			named := make([]string, len(ms))
			for i, m := range ms {
				named[i] = fmt.Sprintf("%q at line %d", m.text, line(m))
			}
			fix := "keep one, on the comment whose violation breaks something (lost data, a deadlock, a leak), " +
				"and make the others plain sentences that say what goes wrong"
			if !slices.ContainsFunc(ms, mark.warns) {
				fix = "drop the markers, keep as plain sentences those that say why, and cut those that recount a change"
			}
			pass.Report(analysis.Diagnostic{Pos: ms[1].pos, Category: Warnsign, Message: fmt.Sprintf(
				"%s: %d warning markers in %s (%s): a marker on every comment marks none; %s",
				Warnsign, len(ms), u.name, strings.Join(named, ", "), fix)})
		}
	}
}

// warns reports whether m is the marker of a warning. A NOTE: or an NB: is an
// aside, whose reader loses nothing by it.
func (m mark) warns() bool {
	t := strings.ToUpper(m.text)
	return t != "NOTE:" && t != "NB:"
}

// maxNotes is how many markers a unit may hold when fewer than two of them
// warn: two asides drown no warning.
const maxNotes = 2

// runs splits ms, in source order, where two markers sit more than window
// lines apart, and keeps the runs that drown a warning: two that warn, or
// more than maxNotes of any kind.
func runs(ms []mark, line func(mark) int) [][]mark {
	var out [][]mark
	start := 0
	for i := 1; i <= len(ms); i++ {
		if i < len(ms) && line(ms[i])-line(ms[i-1]) <= window {
			continue
		}
		run, warn := ms[start:i], 0
		for _, m := range run {
			if m.warns() {
				warn++
			}
		}
		if warn >= 2 || len(run) > maxNotes {
			out = append(out, run)
		}
		start = i
	}
	return out
}

// tableSep matches the line under a markdown table's header, "---|---" or
// "| :--- | ---: |": a comment holding one is a table, and a pipe on a
// line of it marks a cell.
var tableSep = regexp.MustCompile(`(?m)^\s*\|?\s*:?-{3,}:?\s*\|`)

// parallels reports whether m repeats o on another arm of the same switch:
// one invariant stated on each arm it holds for, as "NOTE: always modify
// pendingHistograms and histogramSeries together" on each histogram case.
func (m mark) parallels(o mark) bool {
	return m.arm.body.IsValid() && m.arm.body == o.arm.body && m.arm.clause != o.arm.clause &&
		m.text == o.text && m.words == o.words
}

// openingWords are the first two words after the marker of a line, which
// a note repeated on parallel arms shares: "always modify".
func openingWords(text, marker string) string {
	_, rest, _ := strings.Cut(text, strings.TrimSuffix(marker, ":"))
	words := strings.Fields(strings.ToLower(strings.TrimLeft(rest, ":*_ ")))
	return strings.Join(words[:min(2, len(words))], " ")
}

// switchArms are the case and select clauses of f's switch and select
// statements.
func switchArms(f *ast.File) []arm {
	var out []arm
	ast.Inspect(f, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch s := n.(type) {
		case *ast.SwitchStmt:
			body = s.Body
		case *ast.TypeSwitchStmt:
			body = s.Body
		case *ast.SelectStmt:
			body = s.Body
		default:
			return true
		}
		for _, c := range body.List {
			out = append(out, arm{body.Lbrace, c.Pos(), c.End()})
		}
		return true
	})
	return out
}

// armOf is the innermost arm whose clause holds cg, zero if none.
func armOf(arms []arm, cg *ast.CommentGroup) arm {
	var best arm
	for _, a := range arms {
		if a.clause < cg.Pos() && cg.End() <= a.end && (!best.body.IsValid() || a.end-a.clause < best.end-best.clause) {
			best = a
		}
	}
	return best
}

// tableRows are the elements of f's composite literals, each spanning its
// own lines; a test table's rows are among them.
func tableRows(fset *token.FileSet, f *ast.File) []unit {
	var out []unit
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			for _, e := range lit.Elts {
				if fset.Position(e.End()).Line-fset.Position(e.Pos()).Line > rowLines {
					continue
				}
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
