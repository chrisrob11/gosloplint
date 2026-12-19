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
// comment, or one attached to nothing; a test's doc says what it proves),
// field, inline (outside a function body), body (a long block above code
// that makes a function), body-doc (one opening a function, for its doc),
// body-why (one with nothing to extract, to trim), body-history (one
// recounting history, to cut), narrates, narrates-test (numbered steps in a
// test) and dead-code. What is not prose is not counted: see sizeOf.
//
// One block is exempted with a directive line inside it, and the reason is
// required:
//
//	//gosloplint:comment-ok the grammar table below needs the room
//
// Files forking the Go standard library (under a go_templates directory, or
// whose header opens with the Go Authors' copyright) keep upstream's
// comments and are skipped.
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
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/header"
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
		Doc:  "comment: report comment blocks over a per-kind line limit, comments narrating each step, and packages whose function bodies are over a comment-density ceiling\n\nChecks: length (a doc comment: package 60, file 20, type 10, func 8, value 8 lines by default), field (4), inline (3, outside a function body), body (3, above code that makes a function; body-doc, body-why and body-history where the fix is to move it to a doc, trim it or cut its history), narrates (3 step comments in a row; narrates-test for numbered steps in a test) and density (20% of a package's lines, counting comments in function bodies). " + Escape + " <reason> exempts one block.",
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
		narrates(pass, f, s, lists)
	}
	if s.enabled(Density) {
		density(pass, s.density(), s.densityMinLines(), s.Limits.For(KindInline))
	}
}

// forked reports whether f is the Go standard library's code, whose
// comments are upstream's, not the author's to cut.
func forked(fset *token.FileSet, f *ast.File) bool {
	return header.FromGo(f, fset.Position(f.Package).Filename)
}

// length reports each block of f over its kind's limit, under the check
// its fix belongs to; and, under length, each escape with no reason.
func length(pass *analysis.Pass, f *ast.File, s Settings, lists []stmtList) {
	docs := classify(f)
	bodies, owned := funcBodies(f), owners(f)
	dead := deadBlocks(pass.Fset, f, docs.kinds, lists)
	inDead := map[*ast.CommentGroup]bool{}
	for _, b := range dead {
		for _, cg := range b.groups {
			inDead[cg] = true
		}
	}
	for _, cg := range f.Comments {
		if exempt(pass, cg, s) {
			continue
		}
		kind := docs.kinds[cg]
		limit := s.Limits.For(kind)
		if inDead[cg] {
			if b, head := dead[cg]; head && s.enabled(DeadCode) {
				reportDead(pass, b, limit)
			}
			continue
		}
		n := sizeOf(pass.Fset, cg, limit)
		if n.counted <= limit {
			continue
		}
		inBody := kind == KindInline && slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool { return b.Lbrace < cg.Pos() && cg.End() <= b.Rbrace })
		if inBody {
			b, ok := body{pass, f, lists, owned}.fix(cg)
			if !ok || !s.enabled(b.check) {
				continue
			}
			pass.Report(analysis.Diagnostic{Pos: cg.Pos(), Category: b.check, Message: fmt.Sprintf(
				"%s: comment in a function body is %s, limit %d: %s, or exempt the block with %s <reason>", b.check, n, limit, b.fix, Escape)})
			continue
		}
		if b := (body{pass, f, lists, owned}); kind == KindValue && slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool { return b.Lbrace < cg.Pos() && cg.End() <= b.Rbrace }) {
			if s.enabled(BodyWhy) {
				pass.Report(analysis.Diagnostic{Pos: cg.Pos(), Category: BodyWhy, Message: fmt.Sprintf(
					"%s: comment in a function body is %s, limit %d: %s, or exempt the block with %s <reason>", BodyWhy, n, limit, b.aboveLocal(cg), Escape)})
			}
			continue
		}
		check, label := Length, string(kind)
		switch {
		case kind == KindField:
			check = Field
		case kind == KindInline:
			check = Inline
		case docs.sections[cg]:
			label = "section"
		}
		if !s.enabled(check) {
			continue
		}
		pass.Report(analysis.Diagnostic{Pos: cg.Pos(), Category: check, Message: fmt.Sprintf(
			"%s: %s comment is %s, limit %d: %s, or exempt the block with %s <reason>",
			check, label, n, limit, docFix(pass, docs, cg), Escape)})
	}
}

// reportDead reports a block of commented-out code over limit lines, at its
// first comment, naming the lines of each other comment it spans.
func reportDead(pass *analysis.Pass, b deadBlock, limit int) {
	line := func(p token.Pos) int { return pass.Fset.Position(p).Line }
	total := 0
	var also []string
	for i, cg := range b.groups {
		total += line(cg.End()) - line(cg.Pos()) + 1
		if i > 0 {
			also = append(also, fmt.Sprintf("%d-%d", line(cg.Pos()), line(cg.End())))
		}
	}
	if total <= limit {
		return
	}
	span := ""
	if len(also) > 0 {
		span = fmt.Sprintf(" (lines %d-%d, %s, one block)", line(b.groups[0].Pos()), line(b.groups[0].End()), strings.Join(also, ", "))
	}
	pass.Report(analysis.Diagnostic{Pos: b.groups[0].Pos(), Category: DeadCode, Message: fmt.Sprintf(
		"%s: comment is %d lines%s, %d of them commented-out Go code: %s", DeadCode, total, span, b.code, deadFix(pass.Fset, b))})
}

// exempt reports whether a directive in cg exempts it, and reports, under
// length, each directive with no reason, which exempts nothing.
func exempt(pass *analysis.Pass, cg *ast.CommentGroup, s Settings) bool {
	out := false
	for _, c := range cg.List {
		why, ok := escapeReason(c.Text)
		switch {
		case !ok:
		case why == "" || reason.Vacuous(why):
			if s.enabled(Length) {
				pass.Report(analysis.Diagnostic{Pos: c.Pos(), Category: Length, Message: Length + ": " + escapeProblem(why)})
			}
		default:
			out = true
		}
	}
	return out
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

// docs is what a file's comments document.
type docs struct {
	kinds map[*ast.CommentGroup]Kind
	// nodes are the declarations, specs and fields the docs are of.
	nodes map[*ast.CommentGroup]ast.Node
	// sections are the comments between the fields or methods of a type,
	// which are file comments: a heading for the members below.
	sections map[*ast.CommentGroup]bool
	// siblings are the fields of the struct a field sits in.
	siblings map[ast.Node][]*ast.Field
}

// classify maps every comment group of f to the kind of node it documents.
func classify(f *ast.File) docs {
	out := docs{map[*ast.CommentGroup]Kind{}, map[*ast.CommentGroup]ast.Node{}, map[*ast.CommentGroup]bool{}, map[ast.Node][]*ast.Field{}}
	var members []*ast.FieldList
	assign := func(k Kind, n ast.Node, groups ...*ast.CommentGroup) {
		for _, cg := range groups {
			if _, seen := out.kinds[cg]; cg != nil && !seen {
				out.kinds[cg], out.nodes[cg] = k, n
			}
		}
	}
	assign(KindPackage, f, f.Doc)
	ast.Inspect(f, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			assign(KindFunc, d, d.Doc)
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				assign(KindType, d, d.Doc)
			case token.IMPORT:
			default:
				assign(KindValue, d, d.Doc)
			}
		case *ast.TypeSpec:
			assign(KindType, d, d.Doc, d.Comment)
		case *ast.ValueSpec:
			assign(KindValue, d, d.Doc, d.Comment)
		case *ast.InterfaceType:
			members = append(members, d.Methods)
			for _, m := range d.Methods.List {
				if len(m.Names) > 0 {
					assign(KindFunc, m, m.Doc, m.Comment)
				}
			}
		case *ast.StructType:
			members = append(members, d.Fields)
			for _, fd := range d.Fields.List {
				out.siblings[fd] = d.Fields.List
			}
		case *ast.Field:
			assign(KindField, d, d.Doc, d.Comment)
		}
		return true
	})
	for _, cg := range f.Comments {
		if _, seen := out.kinds[cg]; seen {
			continue
		}
		out.kinds[cg] = KindFile
		for _, d := range f.Decls {
			if d.Pos() <= cg.Pos() && cg.End() <= d.End() {
				out.kinds[cg] = KindInline
				break
			}
		}
		for _, m := range members {
			if m.Opening < cg.Pos() && cg.End() <= m.Closing && !inMember(m, cg) {
				out.kinds[cg], out.sections[cg] = KindFile, true
			}
		}
	}
	return out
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

// annotation reports whether text is a line of input to a generator, as
// swaggo reads, "// @Summary ...", "// @Param ...": not prose.
func annotation(text string) bool {
	rest, ok := strings.CutPrefix(text, "// @")
	return ok && rest != "" && (rest[0] >= 'a' && rest[0] <= 'z' || rest[0] >= 'A' && rest[0] <= 'Z')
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
