package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint"
	"github.com/chrisrob11/gosloplint/comment"
	"github.com/chrisrob11/gosloplint/emptyskip"
	"github.com/chrisrob11/gosloplint/internal/clone"
	"github.com/chrisrob11/gosloplint/internal/ignore"
	"github.com/chrisrob11/gosloplint/internal/reason"
)

const ignoresUsage = `usage: gosloplint ignores [-json] [packages]

Lists every //gosloplint:ignore directive in the packages named (default
./...), their tests and their go.mod files, and every //gosloplint:comment-ok,
//gosloplint:dupl-ok and //emptyskip:ok exemption, with its position, what it
names and its reason, so a reviewer can see what was waved through. One that
suppresses nothing, for want of a reason that says something or for naming
an unknown analyzer or check, is marked. With -json it prints a JSON array.
Flags:
`

// exemption is one directive ignores lists.
type exemption struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Kind is the directive without its slashes: gosloplint:ignore,
	// gosloplint:comment-ok, gosloplint:dupl-ok or emptyskip:ok.
	Kind     string `json:"kind"`
	Analyzer string `json:"analyzer,omitempty"`
	Check    string `json:"check,omitempty"`
	Reason   string `json:"reason"`
	// Honoured is whether gosloplint acts on it.
	Honoured bool `json:"honoured"`
	// Problem is why it is not honoured, "" when it is.
	Problem string `json:"problem,omitempty"`
}

// runIgnores is `gosloplint ignores`.
func runIgnores(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("ignores", ignoresUsage, stderr)
	asJSON := fs.Bool("json", false, "print a JSON array")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pkgs, err := load(packages.NeedName|packages.NeedFiles|packages.NeedModule, true, fs.Args())
	if err != nil {
		return fail(err)
	}
	found, err := exemptions(pkgs)
	if err != nil {
		return fail(err)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(found); err != nil {
			return fail(err)
		}
		return 0
	}
	idle := 0
	for _, e := range found {
		line := fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.directive())
		if !e.Honoured {
			idle++
			line += "  [suppresses nothing: " + e.Problem + "]"
		}
		_, _ = fmt.Fprintln(stdout, line)
	}
	_, _ = fmt.Fprintf(stderr, "gosloplint ignores: %d directive(s), %d of them suppressing nothing\n", len(found), idle)
	return 0
}

// directive is e as written in the source.
func (e exemption) directive() string {
	s := "//" + e.Kind
	if e.Analyzer != "" {
		s += " " + e.Analyzer
	}
	if e.Check != "" {
		s += ":" + e.Check
	}
	if e.Reason != "" {
		s += " " + e.Reason
	}
	return s
}

// exemptions are the directives of pkgs' files, every build variant's and
// those no build includes, and of their modules' go.mod files, by file and
// line.
func exemptions(pkgs []*packages.Package) ([]exemption, error) {
	fset := token.NewFileSet()
	known := gosloplint.Checks()
	var out []exemption
	seen := map[string]bool{}
	add := func(d *ignore.Directive) {
		e := exemption{Kind: strings.TrimPrefix(ignore.Prefix, "//"), Analyzer: d.Analyzer, Check: d.Check, Reason: d.Reason}
		e.File, e.Line = rel(fset.Position(d.Pos).Filename), fset.Position(d.Pos).Line
		e.Problem = shortProblem(d.Reason, ignore.Problem(d, known))
		e.Honoured = e.Problem == ""
		out = append(out, e)
	}
	for _, p := range pkgs {
		for _, name := range slices.Concat(p.GoFiles, p.IgnoredFiles) {
			if seen[name] || !strings.HasSuffix(name, ".go") {
				continue
			}
			seen[name] = true
			f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			for _, d := range ignore.Parse(fset, f) {
				add(d)
			}
			for _, cg := range f.Comments {
				for _, c := range cg.List {
					if e, ok := alias(c.Text); ok {
						e.File, e.Line = rel(name), fset.Position(c.Pos()).Line
						out = append(out, e)
					}
				}
			}
		}
		if p.Module == nil || p.Module.GoMod == "" || seen[p.Module.GoMod] {
			continue
		}
		seen[p.Module.GoMod] = true
		data, err := os.ReadFile(p.Module.GoMod)
		if err != nil {
			return nil, err
		}
		mf, err := modfile.ParseLax(p.Module.GoMod, data, nil)
		if err != nil {
			return nil, err
		}
		tf := fset.AddFile(p.Module.GoMod, -1, len(data))
		tf.SetLinesForContent(data)
		for _, d := range ignore.ParseMod(tf, mf.Syntax) {
			add(d)
		}
	}
	slices.SortFunc(out, func(a, b exemption) int {
		return cmp.Or(strings.Compare(a.File, b.File), a.Line-b.Line)
	})
	return out, nil
}

// alias is the //gosloplint:comment-ok, //gosloplint:dupl-ok or
// //emptyskip:ok exemption the comment text is, with its reason, and
// whether it is one.
func alias(text string) (exemption, bool) {
	for _, prefix := range []string{comment.Escape, clone.Directive, emptyskip.Marker} {
		rest, ok := strings.CutPrefix(text, prefix)
		if !ok || rest != "" && !strings.ContainsRune(" \t:-—", []rune(rest)[0]) {
			continue
		}
		e := exemption{Kind: strings.TrimPrefix(prefix, "//"), Reason: strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(rest), "-—:"))}
		e.Problem = shortProblem(e.Reason, "")
		e.Honoured = e.Problem == ""
		return e, true
	}
	return exemption{}, false
}

// shortProblem is what ignores shows for a directive with the reason text
// that ignore.Problem judged with msg: "" when nothing is wrong.
func shortProblem(text, msg string) string {
	switch {
	case text == "":
		return "no reason"
	case reason.Vacuous(text):
		return "the reason says nothing"
	}
	return strings.TrimPrefix(msg, ignore.Prefix+" ")
}
