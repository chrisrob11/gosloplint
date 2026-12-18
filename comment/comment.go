// Package comment defines an Analyzer that reports comment blocks longer
// than a per-kind line limit, runs of comments narrating each step of a
// function, and packages whose function bodies are comment-dense. Each
// finding says what to cut and what to keep, so a block is shortened
// rather than deleted.
//
// Each kind of block carries its own limit: package, file (attached to no
// declaration), type, func (an interface method's doc too), field, value
// and inline (inside a declaration, documenting nothing). What a block
// documents comes from the AST. The checks split by fix: length (a doc
// comment, or one attached to nothing), field, inline (outside a function
// body), body (a long block above code a function could take) and narrates.
//
// One block is exempted with a directive line inside it, and the reason is
// required:
//
//	//gosloplint:comment-ok the grammar table below needs the room
//
// Files forking the Go standard library (under a go_templates directory, or
// carrying the Go Authors' header) keep upstream's comments and are skipped.
//
// Go directive lines (//go:generate, //nolint:x, the escape itself) are not
// prose and are not counted, nor is the blank // gofmt puts before a
// directive it moves to the end of a doc comment.
//
// The density check is per package: comment lines inside function bodies
// over those and the code lines of its non-test, non-generated files. Doc
// comments are in no count. A package smaller than DensityMinLines is not
// held to it. It is reported once, on the file with the most.
//
// Generated files are skipped.
package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/listflag"
	"github.com/chrisrob11/gosloplint/internal/reason"
)

// Escape is the directive that exempts one comment block. A reason must
// follow it.
const Escape = "//gosloplint:comment-ok"

// Analyzer reports long comment blocks and comment-dense packages. Its
// settings come from flags; New builds one with explicit settings instead.
var Analyzer = newAnalyzer(&Settings{}, true)

// New returns a comment Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("comment.New: " + err.Error())
	}
	return newAnalyzer(&s, false)
}

func newAnalyzer(s *Settings, withFlags bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "comment",
		Doc:  "comment: report comment blocks over a per-kind line limit, comments narrating each step, and packages whose function bodies are over a comment-density ceiling\n\nChecks: length (a doc comment: package 60, file 20, type 10, func 8, value 8 lines by default), field (4), inline (3, outside a function body), body (3, above code a function could take), narrates (3 step comments in a row) and density (20% of a package's lines, counting comments in function bodies). " + Escape + " <reason> exempts one block.",
		URL:  "https://github.com/chrisrob11/gosloplint#comment",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		run(pass, *s)
		return nil, nil
	}
	if withFlags {
		a.Flags.Var(listflag.List{Items: &s.Disable}, "disable", "comma-separated checks not to run: "+strings.Join(Checks, ", "))
		for _, f := range []struct {
			k Kind
			p *int
		}{
			{KindPackage, &s.Limits.Package}, {KindFile, &s.Limits.File}, {KindType, &s.Limits.Type},
			{KindFunc, &s.Limits.Func}, {KindField, &s.Limits.Field}, {KindValue, &s.Limits.Value},
			{KindInline, &s.Limits.Inline},
		} {
			a.Flags.IntVar(f.p, string(f.k), 0, fmt.Sprintf("longest %s comment block, in lines (0: %d)", f.k, DefaultLimits.For(f.k)))
		}
		a.Flags.IntVar(&s.Density, "density", 0, fmt.Sprintf("per-package comment ceiling, in percent (0: %d)", DefaultDensity))
		a.Flags.IntVar(&s.DensityMinLines, "density-min-lines", 0,
			fmt.Sprintf("non-blank lines below which a package is not held to the ceiling (0: %d)", DefaultDensityMinLines))
	}
	return a
}

func run(pass *analysis.Pass, s Settings) {
	for _, f := range pass.Files {
		if ast.IsGenerated(f) || forked(pass.Fset, f) {
			continue
		}
		lists := stmtLists(funcBodies(f))
		length(pass, f, s, lists)
		if s.enabled(Narrates) {
			narrates(pass, f, lists)
		}
	}
	if s.enabled(Density) {
		density(pass, s.density(), s.densityMinLines())
	}
}

// forked reports whether f forks the Go standard library: it sits under a
// go_templates directory, or carries the Go Authors' copyright header. It
// keeps upstream's comments, which are not the author's to cut.
func forked(fset *token.FileSet, f *ast.File) bool {
	name := filepath.ToSlash(fset.Position(f.Package).Filename)
	if slices.Contains(strings.Split(name, "/"), "go_templates") {
		return true
	}
	for _, cg := range f.Comments {
		if cg.Pos() >= f.Package {
			break
		}
		if strings.Contains(cg.Text(), "The Go Authors") {
			return true
		}
	}
	return false
}

// length reports each block of f over its kind's limit, under the check
// its fix belongs to; and, under length, each escape with no reason.
func length(pass *analysis.Pass, f *ast.File, s Settings, lists []stmtList) {
	kinds, sections := classify(f)
	bodies := funcBodies(f)
	for _, cg := range f.Comments {
		exempt := false
		for _, c := range cg.List {
			why, ok := escapeReason(c.Text)
			switch {
			case !ok:
			case why == "" || reason.Vacuous(why):
				if s.enabled(Length) {
					pass.Report(analysis.Diagnostic{Pos: c.Pos(), Category: Length, Message: Length + ": " + escapeProblem(why)})
				}
			default:
				exempt = true
			}
		}
		if exempt {
			continue
		}
		kind := kinds[cg]
		n, limit := countedLines(pass.Fset, cg), s.Limits.For(kind)
		if n <= limit {
			continue
		}
		inBody := kind == KindInline && slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool { return b.Lbrace < cg.Pos() && cg.End() <= b.Rbrace })
		check, label := Length, string(kind)
		switch {
		case inBody:
			check = Body
		case kind == KindField:
			check = Field
		case kind == KindInline:
			check = Inline
		case sections[cg]:
			label = "section"
		}
		if !s.enabled(check) || check == Body && !extractable(pass.Fset, f.Comments, lists, cg) {
			continue
		}
		if check == Body {
			pass.Report(analysis.Diagnostic{Pos: cg.Pos(), Category: Body, Message: fmt.Sprintf(
				"%s: comment in a function body is %d lines, limit %d: a long explanation above several statements says the code wants a name; "+
					"move the lines it explains into a function whose name and doc comment carry it, and cut what narrates the next lines, "+
					"or exempt the block with %s <reason>", Body, n, limit, Escape)})
			continue
		}
		pass.Report(analysis.Diagnostic{Pos: cg.Pos(), Category: check, Message: fmt.Sprintf(
			"%s: %s comment is %d lines, limit %d: %s, or exempt the block with %s <reason>",
			check, label, n, limit, fixFor(kind, label), Escape)})
	}
}

// fixFor says what to cut and what to keep in a block of kind k, labelled
// label in the message.
func fixFor(k Kind, label string) string {
	switch {
	case label == "section":
		return "it is attached to no declaration; keep what the group's members share (a contract, an invariant) " +
			"and move the rest to the type's doc or to the members it is about"
	case k == KindFile:
		return "it is attached to no declaration; make what matters the doc comment of the declaration it explains, or the package doc, " +
			"and cut the rest"
	case k == KindInline:
		return "cut what restates the lines beside it and keep only what the code cannot say, " +
			"or move the explanation to the doc comment of the declaration it sits in"
	case k == KindField:
		return "say what the field holds, its unit and what its zero value means; move user-facing configuration docs " +
			"(syntax, examples, every accepted value) to the type's doc or a doc page and link it"
	case k == KindPackage:
		return "keep what the package is for and where to start; move reference detail to a doc page and link it"
	}
	return "trim it to the contract: what it returns, its errors, what nil or the zero value does, whether it is safe " +
		"for concurrent use; cut what restates the name or signature, narrates the body step by step or recounts history, " +
		"and move reference detail to the package doc or a doc page"
}

// funcBodies are the bodies of f's functions and function literals.
func funcBodies(f *ast.File) []*ast.BlockStmt {
	var out []*ast.BlockStmt
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Body != nil {
				out = append(out, n.Body)
			}
		case *ast.FuncLit:
			out = append(out, n.Body)
		}
		return true
	})
	return out
}

// escapeProblem is what is wrong with an escape whose reason, why, is
// missing or would fit any comment: either way it exempts nothing.
func escapeProblem(why string) string {
	if why == "" {
		return Escape + " needs a reason after it, saying why this block needs the room"
	}
	return fmt.Sprintf("%s %q is no reason, it would fit any comment: say why this block needs the room, or cut it; until then it exempts nothing", Escape, why)
}

// escapeReason reports whether text is the escape directive, and the reason
// after it.
func escapeReason(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, Escape)
	if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// classify maps every comment group of f to the kind of node it documents,
// and returns the groups between the fields or methods of a type, which
// are file comments: a section heading for the members below.
func classify(f *ast.File) (map[*ast.CommentGroup]Kind, map[*ast.CommentGroup]bool) {
	kinds := map[*ast.CommentGroup]Kind{}
	var members []*ast.FieldList
	assign := func(k Kind, groups ...*ast.CommentGroup) {
		for _, cg := range groups {
			if _, seen := kinds[cg]; cg != nil && !seen {
				kinds[cg] = k
			}
		}
	}
	assign(KindPackage, f.Doc)
	ast.Inspect(f, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			assign(KindFunc, d.Doc)
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				assign(KindType, d.Doc)
			case token.IMPORT:
			default:
				assign(KindValue, d.Doc)
			}
		case *ast.TypeSpec:
			assign(KindType, d.Doc, d.Comment)
		case *ast.ValueSpec:
			assign(KindValue, d.Doc, d.Comment)
		case *ast.InterfaceType:
			members = append(members, d.Methods)
			for _, m := range d.Methods.List {
				if len(m.Names) > 0 {
					assign(KindFunc, m.Doc, m.Comment)
				}
			}
		case *ast.StructType:
			members = append(members, d.Fields)
		case *ast.Field:
			assign(KindField, d.Doc, d.Comment)
		}
		return true
	})
	sections := map[*ast.CommentGroup]bool{}
	for _, cg := range f.Comments {
		if _, seen := kinds[cg]; seen {
			continue
		}
		kinds[cg] = KindFile
		for _, d := range f.Decls {
			if d.Pos() <= cg.Pos() && cg.End() <= d.End() {
				kinds[cg] = KindInline
				break
			}
		}
		for _, m := range members {
			if m.Opening < cg.Pos() && cg.End() <= m.Closing && !inMember(m, cg) {
				kinds[cg], sections[cg] = KindFile, true
			}
		}
	}
	return kinds, sections
}

// inMember reports whether cg lies inside one of the fields or methods of
// m, as in a nested struct type, rather than between them.
func inMember(m *ast.FieldList, cg *ast.CommentGroup) bool {
	for _, fd := range m.List {
		if fd.Pos() <= cg.Pos() && cg.End() <= fd.End() {
			return true
		}
	}
	return false
}

// countedLines is the block's length in lines, without its directive lines
// and the blank // gofmt puts before a directive it moves.
func countedLines(fset *token.FileSet, cg *ast.CommentGroup) int {
	n := fset.Position(cg.End()).Line - fset.Position(cg.Pos()).Line + 1
	for i, c := range cg.List {
		if !directive(c.Text) {
			continue
		}
		n -= fset.Position(c.End()).Line - fset.Position(c.Pos()).Line + 1
		if i > 0 && strings.TrimSpace(strings.TrimPrefix(cg.List[i-1].Text, "//")) == "" && !directive(cg.List[i-1].Text) {
			n--
		}
	}
	return max(n, 0)
}

// directive reports whether text is a Go directive comment: //word:rest
// with no space after the slashes, the word lower-case letters and digits.
func directive(text string) bool {
	body, ok := strings.CutPrefix(text, "//")
	if !ok {
		return false
	}
	word, rest, ok := strings.Cut(body, ":")
	if !ok || word == "" || rest == "" || rest[0] == ' ' {
		return false
	}
	for _, r := range word {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
