package narration

import (
	"go/ast"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// versioned matches a release a sentence names: v1.2, version 1.2, Go 1.21.
// A change pinned to a release ("Renamed from Dump in v0.144.0") is a
// compatibility note for callers, not narration.
var versioned = regexp.MustCompile(`(?i)\bv\d+(?:\.\d+)+\b|\b(?:version|release|since|go) ?\d+\.\d+`)

// history reports each comment block of f whose prose matches a phrase, at
// the line the earliest match starts on. A paragraph from a line opening
// with Deprecated: to the next blank line is godoc's deprecation notice,
// which says what changed by design, so it is not read; nor is a match in
// a sentence naming a release, nor "the old approach" in a benchmark.
func history(pass *analysis.Pass, f *ast.File, phrases []*regexp.Regexp) {
	test := strings.HasSuffix(pass.Fset.Position(f.Package).Filename, "_test.go")
	for _, cg := range f.Comments {
		lines := prose(f, cg)
		text, starts := joinProse(lines, true)
		match := unquoted(text)
		first := []int{len(text), 0}
		bench := inBenchmark(f, cg)
		for _, re := range phrases {
			if bench && re.String() == oldCode || test && strings.Contains(re.String(), citation) {
				continue
			}
			for _, m := range re.FindAllStringSubmatchIndex(match, -1) {
				if m[0] >= first[0] {
					break
				}
				at := m[0]
				if len(m) > 2 && m[2] >= 0 {
					at = m[2]
				}
				if !versioned.MatchString(sentenceAt(match, at)) && !livesInState(match, m) && !parity(match, m) {
					first = m
					break
				}
			}
		}
		if first[0] == len(text) {
			continue
		}
		quote := first[:2]
		if len(first) > 2 {
			quote = first[2:4]
		}
		pass.Report(analysis.Diagnostic{Pos: lines[lineAt(starts, quote[0])].pos, Category: History,
			Message: History + `: "` + text[quote[0]:quote[1]] + `" narrates how the code changed: say what the code does now and why; ` +
				`the story of the change belongs in the commit message`})
	}
}

// codePlace matches where code lives: a file, a path, an identifier, or a
// noun for a unit of code.
var codePlace = regexp.MustCompile(`\.go\b|[\w-]+[./+][\w-]+|\b[a-z]+[A-Z]\w*|\s(?-i:[A-Z])\w+|` +
	`(?i)\b(?:function|func|method|type|package|file|test|helper|step|section|predicate|decorator|template|module|struct|interface|` +
	`handler|layer|footer|menu|protocol|service|cookbook)s?\b`)

// livesInState reports whether the match m of text is "now lives" about
// where data is at run time ("the data now lives in a block", "the file
// now lives where no proxy can write"): its clause names no place code
// lives.
func livesInState(text string, m []int) bool {
	if !strings.HasSuffix(strings.ToLower(text[m[0]:m[1]]), "now lives") {
		return false
	}
	rest := text[m[1]:]
	if i := strings.IndexAny(rest, ".,;:!?"); i >= 0 && (i+1 >= len(rest) || rest[i] != '.' || rest[i+1] == ' ') {
		rest = rest[:i]
	}
	return !codePlace.MatchString(rest)
}

// matching matches the words before an "original implementation" the code is
// kept equal to.
var matching = regexp.MustCompile(`(?i)\b(?:match(?:es|ing)?|mirrors?|mirroring|follow(?:s|ing)?|same as|like|parity with|equivalent to|port of|compatible with) the $`)

// parity reports whether the match m of text names what the code is kept
// equal to, "to match the original implementation" in a port: the reason it
// is written so, not how it changed.
func parity(text string, m []int) bool {
	return strings.HasPrefix(strings.ToLower(text[m[0]:m[1]]), "original ") && matching.MatchString(text[:m[0]])
}

// joinProse joins the words of lines into one line, each line's words
// followed by a space, and returns where each line starts in it. With
// skipDeprecated, a paragraph opening with Deprecated: is left out.
func joinProse(lines []line, skipDeprecated bool) (string, []int) {
	var b strings.Builder
	starts := make([]int, len(lines))
	deprecated := false
	for i, l := range lines {
		starts[i] = b.Len()
		words := strings.Fields(l.text)
		deprecated = skipDeprecated && len(words) > 0 && (deprecated || words[0] == "Deprecated:")
		if len(words) > 0 && !deprecated {
			b.WriteString(strings.Join(words, " "))
			b.WriteByte(' ')
		}
	}
	return b.String(), starts
}

// lineAt is the index of the line holding offset off of joined prose.
func lineAt(starts []int, off int) int {
	at := 0
	for i, s := range starts {
		if s <= off {
			at = i
		}
	}
	return at
}

// sentenceAt is the sentence of text holding offset at: from the last ". ",
// "! " or "? " before it to the next one after it.
func sentenceAt(text string, at int) string {
	start, end := sentenceBounds(text, at)
	return text[start:end]
}

// sentenceBounds are the start and end offsets of sentenceAt.
func sentenceBounds(text string, at int) (int, int) {
	start, end := 0, len(text)
	for _, sep := range []string{". ", "! ", "? "} {
		if i := strings.LastIndex(text[:at], sep); i >= 0 && i+len(sep) > start {
			start = i + len(sep)
		}
		if i := strings.Index(text[at:], sep); i >= 0 && at+i+1 < end {
			end = at + i + 1
		}
	}
	return start, end
}

// sentenceAfter is the sentence after the one holding offset at, "" if none.
func sentenceAfter(text string, at int) string {
	_, end := sentenceBounds(text, at)
	for end < len(text) && strings.ContainsRune(".!? ", rune(text[end])) {
		end++
	}
	if end >= len(text) {
		return ""
	}
	return sentenceAt(text, end)
}

// inBenchmark reports whether cg sits in a Benchmark function, where "the
// old approach" names the baseline a benchmark compares against.
func inBenchmark(f *ast.File, cg *ast.CommentGroup) bool {
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Benchmark") && fn.Pos() <= cg.Pos() && cg.End() <= fn.End() {
			return true
		}
	}
	return false
}

// unquoted returns text with the inside of each closed "…", `…` and “…”
// span blanked to spaces of the same byte length, so a quoted example such as
// a reply format is not read as narration and match offsets still index text.
// An opening quote with no close is left as it is.
func unquoted(text string) string {
	b := []byte(text)
	for _, q := range [][2]string{{`"`, `"`}, {"`", "`"}, {"“", "”"}} {
		for from := 0; ; {
			open := strings.Index(text[from:], q[0])
			if open < 0 {
				break
			}
			inner := from + open + len(q[0])
			end := strings.Index(text[inner:], q[1])
			if end < 0 {
				break
			}
			for i := inner; i < inner+end; i++ {
				b[i] = ' '
			}
			from = inner + end + len(q[1])
		}
	}
	return string(b)
}
