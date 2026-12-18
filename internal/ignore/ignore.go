// Package ignore is the per-site escape hatch every analyzer shares: a
// directive line
//
//	//gosloplint:ignore <analyzer>[:<check>] <reason>
//
// suppresses the named analyzer's findings, of one check or all of them, on
// its own line and the line below; in a declaration's doc comment, the
// whole declaration with its doc. Wrap applies it around each analyzer's
// Run, and reports a directive that cannot be trusted: one with no reason or
// a reason that says nothing (Vacuous), an unknown analyzer or check, or one
// that suppresses nothing. It also points each finding at its guidance, the
// URL of its section of the analyzer's doc. ParseMod reads the same
// directives from a go.mod file.
package ignore

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/guide"
)

// Prefix starts a directive line.
const Prefix = "//gosloplint:ignore"

// Category is the Diagnostic.Category of a finding about a directive.
const Category = "ignore"

// Directive is one directive line and the lines it covers.
type Directive struct {
	Pos      token.Pos
	Analyzer string
	Check    string // "" for every check of Analyzer
	Reason   string
	file     string
	// spans are the inclusive line ranges covered.
	spans [][2]int
}

// Parse returns the directives of f, in source order, nil for a generated
// file, which no analyzer reports on.
func Parse(fset *token.FileSet, f *ast.File) []*Directive {
	if ast.IsGenerated(f) {
		return nil
	}
	decls := docSpans(fset, f)
	var out []*Directive
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			d := parseComment(c.Text, c.Pos(), fset.Position(c.Pos()))
			if d == nil {
				continue
			}
			if span, ok := decls[cg]; ok {
				d.spans = append(d.spans, span)
			}
			out = append(out, d)
		}
	}
	return out
}

// ParseMod returns the directives of a go.mod file, in source order: its
// syntax, as modfile.Parse reads it, and tf, the file holding its lines in
// the file set the findings are positioned in. A directive covers its own
// line and the line below, as in Go source, and also the statement its
// comment is attached to: a whole-line comment directly above a statement,
// or one ending it, covers that statement, and one above a block, as
// `replace (`, the whole block.
func ParseMod(tf *token.File, syntax *modfile.FileSyntax) []*Directive {
	var out []*Directive
	add := func(cs []modfile.Comment, start, end int) {
		for _, c := range cs {
			pos := tf.Pos(c.Start.Byte)
			d := parseComment(c.Token, pos, tf.Position(pos))
			if d == nil {
				continue
			}
			if start > 0 {
				d.spans = append(d.spans, [2]int{start, end})
			}
			out = append(out, d)
		}
	}
	for _, stmt := range syntax.Stmt {
		switch x := stmt.(type) {
		case *modfile.Line:
			add(x.Before, x.Start.Line, x.End.Line)
			add(x.Suffix, x.Start.Line, x.End.Line)
			add(x.After, 0, 0)
		case *modfile.LineBlock:
			add(x.Before, x.Start.Line, x.RParen.Pos.Line)
			add(x.Suffix, x.Start.Line, x.RParen.Pos.Line)
			for _, l := range x.Line {
				add(l.Before, l.Start.Line, l.End.Line)
				add(l.Suffix, l.Start.Line, l.End.Line)
			}
			add(x.RParen.Before, 0, 0)
			add(x.After, 0, 0)
		case *modfile.CommentBlock:
			add(x.Before, 0, 0)
			add(x.After, 0, 0)
		}
	}
	add(syntax.After, 0, 0)
	return out
}

// parseComment is the directive the comment text at pos is, covering its
// own line and the line below; nil when it is not one.
func parseComment(text string, pos token.Pos, at token.Position) *Directive {
	rest, ok := strings.CutPrefix(text, Prefix)
	if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return nil
	}
	target, reason := strings.TrimSpace(rest), ""
	if i := strings.IndexAny(target, " \t"); i >= 0 {
		target, reason = target[:i], target[i:]
	}
	name, check, _ := strings.Cut(target, ":")
	return &Directive{Pos: pos, Analyzer: name, Check: check, Reason: strings.TrimSpace(reason), file: at.Filename,
		spans: [][2]int{{at.Line, at.Line + 1}}}
}

// docSpans maps each doc comment of f's declarations to the lines from the
// doc to the declaration's end.
func docSpans(fset *token.FileSet, f *ast.File) map[*ast.CommentGroup][2]int {
	out := map[*ast.CommentGroup][2]int{}
	add := func(doc *ast.CommentGroup, end token.Pos) {
		if doc != nil {
			out[doc] = [2]int{fset.Position(doc.Pos()).Line, fset.Position(end).Line}
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			add(d.Doc, d.End())
		case *ast.GenDecl:
			add(d.Doc, d.End())
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					add(s.Doc, s.End())
				case *ast.ValueSpec:
					add(s.Doc, s.End())
				}
			}
		}
	}
	return out
}

// Reasoned reports whether d gives a reason that says something, the
// condition for it to suppress anything.
func (d *Directive) Reasoned() bool {
	return d.Reason != "" && !Vacuous(d.Reason)
}

// vacuous are the phrases that, alone or together, make a reason that
// would fit any finding, and the fillers between them ("this is", "here").
var vacuous = phrases(
	"false positive", "false positives", "fp", "intentional", "intentionally", "intended", "deliberate",
	"deliberately", "on purpose", "by design", "as designed", "not applicable", "n/a", "ok", "okay", "fine",
	"expected", "ignore", "ignored", "todo", "wip", "legacy", "see above", "not a bug", "known", "known issue",
	"this", "is", "it", "it's", "its", "a", "the", "here", "just",
)

// phrases splits each phrase into the words Vacuous compares.
func phrases(list ...string) [][]string {
	out := make([][]string, len(list))
	for i, p := range list {
		out[i] = words(p)
	}
	return out
}

// words are the runs of letters and digits of s, lower-cased.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Vacuous reports whether reason says nothing about the code it sits on:
// it is made only of phrases such as "false positive", "intentional", "by
// design", "ok" or "todo", with punctuation and fillers ("this is", "here")
// between them. A reason with any other word says something.
func Vacuous(reason string) bool {
	w := words(reason)
	for len(w) > 0 {
		n := 0
		for _, p := range vacuous {
			if len(p) > n && len(p) <= len(w) && slices.Equal(w[:len(p)], p) {
				n = len(p)
			}
		}
		if n == 0 {
			return false
		}
		w = w[n:]
	}
	return true
}

// Covers reports whether d, well formed, suppresses a finding of check at
// pos.
func (d *Directive) Covers(fset *token.FileSet, check string, pos token.Pos) bool {
	if !d.Reasoned() || d.Check != "" && d.Check != check {
		return false
	}
	p := fset.Position(pos)
	return p.Filename == d.file && slices.ContainsFunc(d.spans, func(s [2]int) bool { return s[0] <= p.Line && p.Line <= s[1] })
}

// Wrap returns a copy of each analyzer whose findings the pass's
// directives naming it suppress, each finding carrying its guidance's URL.
// known maps every analyzer name, enabled or not, to its checks. Each copy
// also reports the directives naming its analyzer that are untrustworthy
// (see Problem), or that suppress nothing when its Run succeeds; the first
// copy reports those naming no known analyzer. elsewhere maps an analyzer
// to those of its checks that no pass reports, so a directive naming one
// is never stale here.
func Wrap(analyzers []*analysis.Analyzer, known, elsewhere map[string][]string) []*analysis.Analyzer {
	out := make([]*analysis.Analyzer, len(analyzers))
	for i, a := range analyzers {
		w := *a
		if u := guide.URL(a.Name, ""); u != "" {
			w.URL = u
		}
		first := i == 0
		w.Run = func(pass *analysis.Pass) (any, error) {
			var held []analysis.Diagnostic
			inner := *pass
			inner.Report = func(d analysis.Diagnostic) { held = append(held, d) }
			result, err := a.Run(&inner)
			report := func(d analysis.Diagnostic) {
				if d.URL == "" {
					d.URL = guide.URL(a.Name, d.Category)
				}
				pass.Report(d)
			}
			var dirs []*Directive
			for _, f := range pass.Files {
				dirs = append(dirs, Parse(pass.Fset, f)...)
			}
			mine := make([]*Directive, 0, len(dirs))
			for _, d := range dirs {
				if msg := problem(d, a.Name, first, known); msg != "" {
					report(analysis.Diagnostic{Pos: d.Pos, Category: Category, Message: Category + ": " + msg})
				} else if d.Analyzer == a.Name {
					mine = append(mine, d)
				}
			}
			used := map[*Directive]bool{}
			for _, diag := range held {
				i := slices.IndexFunc(mine, func(d *Directive) bool { return d.Covers(pass.Fset, diag.Category, diag.Pos) })
				if i < 0 {
					report(diag)
					continue
				}
				used[mine[i]] = true
			}
			for _, d := range mine {
				if !used[d] && err == nil && !slices.Contains(elsewhere[a.Name], d.Check) {
					report(analysis.Diagnostic{Pos: d.Pos, Category: Category, Message: Category + ": " + Stale(d)})
				}
			}
			return result, err
		}
		out[i] = &w
	}
	return out
}

func (d *Directive) target() string {
	if d.Check == "" {
		return d.Analyzer
	}
	return d.Analyzer + ":" + d.Check
}

// Problem is what is wrong with d as Wrap judges it against known, "" when
// nothing is, for a command that reads directives no analyzer sees: no
// analyzer named, an unknown analyzer or check, or no reason that says
// something.
func Problem(d *Directive, known map[string][]string) string {
	return problem(d, d.Analyzer, true, known)
}

// Stale is the message for d when it suppresses nothing.
func Stale(d *Directive) string {
	return fmt.Sprintf("%s %s suppresses no %s finding: delete it", Prefix, d.target(), d.Analyzer)
}

// Misplaced is the message for d when it sits where it covers nothing, and
// where is where it would cover something, as "into the package doc
// comment".
func Misplaced(d *Directive, where string) string {
	return fmt.Sprintf("%s %s covers nothing here: move it %s", Prefix, d.target(), where)
}

// problem is what is wrong with d for the copy of analyzer to report, ""
// when nothing is or another copy reports it.
func problem(d *Directive, analyzer string, first bool, known map[string][]string) string {
	checks, ok := known[d.Analyzer]
	switch {
	case !ok && !first, ok && d.Analyzer != analyzer:
		return ""
	case d.Analyzer == "":
		return fmt.Sprintf("%s names no analyzer: write %s <analyzer>[:<check>] <reason>", Prefix, Prefix)
	case !ok:
		return fmt.Sprintf("%s names unknown analyzer %q (known: %s)", Prefix, d.Analyzer, strings.Join(slices.Sorted(maps.Keys(known)), ", "))
	case d.Check != "" && len(checks) == 0:
		return fmt.Sprintf("%s %s: %s has no checks to name; write %s %s <reason>", Prefix, d.target(), analyzer, Prefix, analyzer)
	case d.Check != "" && !slices.Contains(checks, d.Check):
		return fmt.Sprintf("%s %s: %s has no check %q (checks: %s)", Prefix, d.target(), analyzer, d.Check, strings.Join(checks, ", "))
	case d.Reason == "":
		return fmt.Sprintf("%s %s needs a reason after it, saying why the finding is wrong here; without one it suppresses nothing",
			Prefix, d.target())
	case Vacuous(d.Reason):
		return fmt.Sprintf("%s %s: %q is no reason, it would fit any finding: name why this code is right as it is, "+
			"one of the cases `gosloplint explain %s` lists under \"When an ignore is right\", or fix the code; until then it suppresses nothing",
			Prefix, d.target(), d.Reason, d.target())
	}
	return ""
}
