package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/header"
)

// fileLines is one file's count of comment lines and code lines.
type fileLines struct {
	f             *ast.File
	comment, code int
}

// density reports the package when the comments inside the function bodies
// of its non-test files are more than ceiling percent of those comments and
// its code, unless the two hold fewer than minLines lines. Doc comments are
// in no count: an API or schema package is rightly doc-heavy, and narration
// lives in bodies. A file the pass cannot read, or that forks the standard
// library, is left out.
func density(pass *analysis.Pass, ceiling, minLines int) {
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
			"start with %s, which has the most (%d lines); cut comments that narrate the next lines, restate the code or recount history, "+
			"and keep the ones that say why",
		Density, pass.Pkg.Name(), percent(comment, total), comment, code, ceiling,
		filepath.Base(pass.Fset.Position(at.f.Package).Filename), at.comment)})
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
	out := fileLines{f: f}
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
