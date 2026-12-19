package comment

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

// size is how long a comment block is: all its lines but directives and
// markers, and those counted against its limit.
type size struct {
	lines, counted int
}

// String says the length as a message does: "14 lines", or "14 lines (11
// counted: blank lines, list openings, code and drawings are not)".
func (s size) String() string {
	if s.counted == s.lines {
		return fmt.Sprintf("%d lines", s.lines)
	}
	return fmt.Sprintf("%d lines (%d counted: blank lines, list openings, code and drawings are not)", s.lines, s.counted)
}

// maxAside is the most lines of code and drawings left out of the count of a
// block that holds little else.
const maxAside = 20

// sizeOf measures cg against limit. A directive, a generator's annotation or
// marker, and the blank // gofmt puts before a directive are no lines at
// all. What is not prose (see aside) is not counted, up to limit lines of it:
// past that it counts, so no block is ever over twice its limit; but for a
// drawing or a syntax, a timeline or a directive's grammar, with next to no
// prose (half of limit at most, none set as code is), of which maxAside lines are left out. An
// example in Go is not one: an example can be cut.
func sizeOf(fset *token.FileSet, cg *ast.CommentGroup, limit int) size {
	lines := textLines(fset, cg)
	items := 0
	for _, l := range lines {
		if listItem.MatchString(l) {
			items++
		}
	}
	var shown []string
	asides, item := 0, false
	for i, l := range lines {
		blank := strings.TrimSpace(l) == ""
		if listItem.MatchString(l) && !drawn.MatchString(l) {
			if items > 1 {
				asides++
			}
			item = true
			continue
		}
		if !blank && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			item = false
		}
		if blank && i > 0 && i < len(lines)-1 || !blank && aside(l, item) {
			asides++
			shown = append(shown, l)
		}
	}
	says := func(l string) bool { return indentedProse.MatchString(l) && !drawn.MatchString(l) }
	if prose := len(lines) - len(shown); prose <= limit/2 && !slices.ContainsFunc(shown, says) && !parsesAsGo(shown) {
		limit = maxAside
	}
	return size{len(lines), len(lines) - min(asides, limit)}
}

// aside reports whether a line that opens no list item is no prose: a line
// of a code block (indented, as godoc reads one, outside a list item, whose
// own further lines are prose), or one with no word in it, as a drawing's
// are.
func aside(l string, item bool) bool {
	return !item && (strings.HasPrefix(l, "\t") || strings.HasPrefix(l, " ")) || !hasWord.MatchString(l) || drawn.MatchString(l)
}

// drawn matches a labelled line of a drawing: one with a bar of four dashes
// or more (Chunk 1: [-------]), a closed one of any length (|---|) or a box
// character in it, or a scale, three numbers or more set apart by runs of
// spaces (ts  0   10   20).
var drawn = regexp.MustCompile(`[-=]{4,}|\|[-=]+\||[\x{2500}-\x{257F}]|(?:\s{2,}\d+){3}`)

// indentedProse matches a sentence set as code is, six plain words in a row:
// the meaning of a value in a list laid out by hand, not a line of a syntax.
var indentedProse = regexp.MustCompile(`(?:\b[a-z']+,? +){5}[a-z']+`)

// listItem matches a line opening a list item: a dash, a star or a bullet,
// or a number with a dot or a parenthesis, and text. One alone is no list but
// prose that opens with its number, as a numbered step does.
var listItem = regexp.MustCompile(`^\s*(?:[-*+•]|\(?\d+[a-z]?[.)])\s+\S`)

// hasWord matches a line with a word in it.
var hasWord = regexp.MustCompile(`\pL{2}`)

// textLines are cg's lines without their comment marks, leaving out its
// directives, annotations and markers, and the blank // gofmt puts before
// a directive or a marker.
func textLines(fset *token.FileSet, cg *ast.CommentGroup) []string {
	var out []string
	for _, c := range cg.List {
		body, line := strings.CutPrefix(c.Text, "//")
		switch {
		case line && (directive(c.Text) || marker.MatchString(body)):
			if n := len(out); n > 0 && strings.TrimSpace(out[n-1]) == "" {
				out = out[:n-1]
			}
		case line && annotation(c.Text):
		case line:
			out = append(out, strings.TrimPrefix(body, " "))
		default:
			body = strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
			out = append(out, dedent(strings.Split(body, "\n"), fset.Position(c.Pos()).Column)...)
		}
	}
	return out
}

// dedent cuts from each line of a /* */ block after the first the tabs that
// indent the code it sits in, at column col, and one more the block's own
// text takes; and the star that opens each of them, when all have one.
func dedent(lines []string, col int) []string {
	rest := lines[1:]
	stars := len(rest) > 0
	for i, l := range rest {
		for range col {
			l = strings.TrimPrefix(l, "\t")
		}
		rest[i] = strings.TrimPrefix(l, " ")
		stars = stars && (strings.HasPrefix(rest[i], "*") || strings.TrimSpace(rest[i]) == "")
	}
	for i, l := range rest {
		if stars {
			rest[i] = strings.TrimPrefix(strings.TrimPrefix(l, "*"), " ")
		}
	}
	return lines
}

// marker matches a line a generator of Kubernetes code reads, less its
// slashes: "+optional", "+kubebuilder:validation:Minimum=1".
var marker = regexp.MustCompile(`^\s?\+[a-z][\w.-]*(?:[:=]\S.*)?$`)
