package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/header"
)

// fileLines is one file's count of comment lines and code lines.
type fileLines struct {
	f             *ast.File
	src           []byte
	comment, code int
}

// density reports the package when the comments inside the function bodies
// of its non-test files are more than ceiling percent of those comments and
// its code, unless the two hold fewer than minLines lines. Doc comments are
// in no count: an API or schema package is rightly doc-heavy, and narration
// lives in bodies. A file the pass cannot read, or that forks the standard
// library, is left out. The message names, in the file with the most, the
// comments to cut and the blocks over limit, the inline limit, to move.
func density(pass *analysis.Pass, ceiling, minLines, limit int) {
	var files []fileLines
	for _, f := range pass.Files {
		name := pass.Fset.Position(f.Package).Filename
		if ast.IsGenerated(f) || forked(pass.Fset, f) || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := pass.ReadFile(name)
		if err != nil {
			continue
		}
		files = append(files, measure(pass.Fset, f, src))
	}
	var comment, code int
	for _, fl := range files {
		comment += fl.comment
		code += fl.code
	}
	total := comment + code
	if len(files) == 0 || total == 0 || total < minLines || comment*100 <= ceiling*total {
		return
	}
	at := densest(files)
	pass.Report(analysis.Diagnostic{Pos: at.f.Package, Category: Density, Message: fmt.Sprintf(
		"%s: package %s is %s comment in its function bodies (%d comment lines in bodies to %d of code), ceiling %d%%: "+
			"start with %s, which has the most (%d lines): %s",
		Density, pass.Pkg.Name(), percent(comment, total), comment, code, ceiling,
		filepath.Base(pass.Fset.Position(at.f.Package).Filename), at.comment, densityFix(pass.Fset, at, limit))})
}

// densityFix says which comments in the bodies of fl's file to cut, which
// to trim and which to keep: one-line comments that narrate the next line
// go; a block over limit lines is trimmed to its why, or moves with a block
// of code into a function whose doc comment carries it; a short why stays. A comment after code on its line is in no count and
// narrates nothing below: it is the why of its own line.
func densityFix(fset *token.FileSet, fl fileLines, limit int) string {
	f := fl.f
	bodies := funcBodies(f)
	srcLines := strings.Split(string(fl.src), "\n")
	var steps, long []string
	for _, cg := range f.Comments {
		if !slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool { return b.Lbrace < cg.Pos() && cg.End() <= b.Rbrace }) ||
			afterCode(fset, srcLines, cg) {
			continue
		}
		line := strconv.Itoa(fset.Position(cg.Pos()).Line)
		switch {
		case step(cg) && !informs.MatchString(cg.Text()):
			steps = append(steps, line)
		case sizeOf(fset, cg, limit).counted > limit:
			long = append(long, line)
		}
	}
	var out []string
	if len(steps) > 0 {
		out = append(out, fmt.Sprintf("cut the %d comments that narrate the next line (%s)", len(steps), lines(steps)))
	}
	if len(long) > 0 {
		out = append(out, fmt.Sprintf("trim each of the %d blocks over %d lines (%s) to its why, or, where it explains a block of code that makes "+
			"a function, move the two together, its doc comment carrying the why, as doc comments are in no count", len(long), limit, lines(long)))
	}
	out = append(out, "cut comments that restate the code or recount history, and keep short ones that say why "+
		"(a constraint, an invariant, a security reason)")
	return strings.Join(out, "; ")
}

// afterCode reports whether cg starts after code on its line.
func afterCode(fset *token.FileSet, src []string, cg *ast.CommentGroup) bool {
	p := fset.Position(cg.Pos())
	if p.Line < 1 || p.Line > len(src) || p.Column-1 > len(src[p.Line-1]) {
		return false
	}
	return strings.TrimSpace(src[p.Line-1][:p.Column-1]) != ""
}

// lines lists the first five of ns as "line a, b, c", and how many more.
func lines(ns []string) string {
	const shown = 5
	if len(ns) <= shown {
		return "line " + strings.Join(ns, ", ")
	}
	return fmt.Sprintf("line %s and %d more", strings.Join(ns[:shown], ", "), len(ns)-shown)
}

// densest is the file with the most comment lines, preferring one that
// declares something over a doc.go, and the first on a tie.
func densest(files []fileLines) fileLines {
	best := files[0]
	for _, fl := range files[1:] {
		hasDecls, bestDecls := len(fl.f.Decls) > 0, len(best.f.Decls) > 0
		if hasDecls && !bestDecls || hasDecls == bestDecls && fl.comment > best.comment {
			best = fl
		}
	}
	return best
}

// percent renders part/whole as a percentage to one decimal place.
func percent(part, whole int) string {
	perMille := part * 1000 / whole
	out := strconv.Itoa(perMille / 10)
	if perMille%10 != 0 {
		out += "." + strconv.Itoa(perMille%10)
	}
	return out + "%"
}

// measure counts f's comment lines inside function bodies and its code
// lines. A comment on its own line is a comment line, and so is each
// further line of a /* */ block; a line with code before its comment is
// code. Directive lines are neither, and blank lines, the lines of a header
// (a license or copyright notice, see header.Is) and comments outside every
// function body are in no count.
func measure(fset *token.FileSet, f *ast.File, src []byte) fileLines {
	bodies := funcBodies(f)
	inBody := func(c *ast.Comment) bool {
		for _, b := range bodies {
			if b.Lbrace < c.Pos() && c.End() <= b.Rbrace {
				return true
			}
		}
		return false
	}
	lines := strings.Split(string(src), "\n")
	text := func(n int) string {
		if n < 1 || n > len(lines) {
			return ""
		}
		return lines[n-1]
	}
	commentLine, directiveLine, uncounted := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for _, cg := range f.Comments {
		if header.Is(f, cg) {
			for n := fset.Position(cg.Pos()).Line; n <= fset.Position(cg.End()).Line; n++ {
				uncounted[n] = true
			}
			continue
		}
		for _, c := range cg.List {
			start := fset.Position(c.Pos())
			end := fset.Position(c.End()).Line
			own := start.Column >= 1 && start.Column-1 <= len(text(start.Line)) &&
				strings.TrimSpace(text(start.Line)[:start.Column-1]) == ""
			counted := commentLine
			if !inBody(c) {
				counted = uncounted
			}
			switch {
			case own && directive(c.Text):
				directiveLine[start.Line] = true
			case own:
				counted[start.Line] = true
			}
			for n := start.Line + 1; n <= end; n++ {
				counted[n] = true
			}
		}
	}
	out := fileLines{f: f, src: src}
	for n := 1; n <= len(lines); n++ {
		switch {
		case commentLine[n]:
			out.comment++
		case directiveLine[n], uncounted[n], strings.TrimSpace(text(n)) == "":
		default:
			out.code++
		}
	}
	return out
}
