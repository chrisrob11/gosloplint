// Package guide reads the guidance in gosloplint's docs, which the binary
// embeds: for each analyzer, and each command that is not one, how to fix a
// finding and when an ignore is right, whole or for one check; and the URL
// of that guidance on GitHub, which every finding carries.
//
// A check's guidance is the section under the doc's heading that names it in
// backticks (### `returns-any`), or before a colon (## dup: ...), preferring
// one under "How to fix".
package guide

import (
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint"
)

// Base is the address of the repository's files on GitHub.
const Base = "https://github.com/chrisrob11/gosloplint/blob/main/"

// Ignore is the topic of the //gosloplint:ignore directive, and the check
// every analyzer reports a directive it cannot trust under.
const Ignore = "ignore"

const (
	fixHeading = "How to fix"
	// The section saying when an ignore is right is headed ignoreHeading in
	// an analyzer's doc, layoutIgnore in layout's.
	ignoreHeading = "When an ignore is right"
	layoutIgnore  = "Suppressing a finding"
)

// Topic is the guidance for one analyzer or command.
type Topic struct {
	Name    string
	Summary string
	// Checks are the checks a directive and `explain` may name, nil for an
	// analyzer of one check.
	Checks []string
	doc    *doc
	// elsewhere maps a check documented in a doc of its own to that doc.
	elsewhere map[string]*doc
}

var topics = sync.OnceValues(func() (map[string]*Topic, error) {
	return build(gosloplint.Docs(), gosloplint.Analyzers(), gosloplint.Checks())
})

// build reads the topic of each analyzer, layout, exp and ignore from fsys.
func build(fsys fs.FS, analyzers []*analysis.Analyzer, checks map[string][]string) (map[string]*Topic, error) {
	out := map[string]*Topic{}
	read := func(path string) (*doc, error) {
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, err
		}
		return parse(path, string(data)), nil
	}
	add := func(name, path, summary string) error {
		d, err := read(path)
		if err != nil {
			return err
		}
		if summary == "" {
			summary = d.title()
		}
		out[name] = &Topic{Name: name, Summary: summary, Checks: checks[name], doc: d}
		return nil
	}
	for _, a := range analyzers {
		first, _, _ := strings.Cut(a.Doc, "\n")
		if err := add(a.Name, "docs/analyzers/"+a.Name+".md", strings.TrimPrefix(first, a.Name+": ")); err != nil {
			return nil, err
		}
	}
	for name, path := range map[string]string{"layout": "docs/layout-command.md", "exp": "docs/exp-command.md", Ignore: "docs/ignore.md"} {
		if err := add(name, path, ""); err != nil {
			return nil, err
		}
	}
	if t := out["dupl"]; t != nil {
		d, err := read("docs/dupl-command.md")
		if err != nil {
			return nil, err
		}
		t.elsewhere = map[string]*doc{"cross": d}
	}
	return out, nil
}

// URL is the address of the guidance for a finding of analyzer's check
// ("" for its core case): the check's section of the analyzer's doc, else
// its "How to fix", else the doc. It is "" for an unknown analyzer.
func URL(analyzer, check string) string {
	ts, err := topics()
	if err != nil {
		return ""
	}
	if check == Ignore {
		analyzer, check = Ignore, ""
	}
	t := ts[analyzer]
	if t == nil {
		return ""
	}
	d, h := t.find(check)
	if h == nil {
		return Base + d.path
	}
	return Base + d.path + "#" + h.anchor
}

// find is the doc and the section of it holding the guidance for check,
// nil for the whole doc.
func (t *Topic) find(check string) (*doc, *heading) {
	if d, ok := t.elsewhere[check]; ok {
		return d, nil
	}
	if h := t.doc.check(check); check != "" && h != nil {
		return t.doc, h
	}
	return t.doc, t.doc.section(fixHeading)
}

// Explain writes the guidance for target, an analyzer or command, alone or
// with ":" and one of its checks, to w: how to fix its findings, or those
// of the check, and when an ignore is right.
func Explain(w io.Writer, target string) error {
	ts, err := topics()
	if err != nil {
		return err
	}
	name, check, _ := strings.Cut(target, ":")
	if check == Ignore {
		name, check = Ignore, ""
	}
	t := ts[name]
	if t == nil || check != "" && !slices.Contains(t.Checks, check) {
		return &UnknownError{Target: target, Nearest: nearest(ts, name, target)}
	}
	d, h := t.find(check)
	summary := t.summary(check)
	if d != t.doc {
		summary = d.title()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n%s\n\n", target, summary, URL(name, check))
	if h == nil {
		b.WriteString(d.body())
	} else {
		b.WriteString(d.text(h))
	}
	if check == "" && len(t.Checks) > 0 {
		fmt.Fprintf(&b, "\nChecks: %s. Run gosloplint explain %s:<check> for one.\n", strings.Join(t.Checks, ", "), name)
	}
	ign := t.doc.section(ignoreHeading)
	if ign == nil {
		ign = t.doc.section(layoutIgnore)
	}
	if ign != nil && ign != h {
		b.WriteString("\n" + t.doc.text(ign))
	}
	_, err = io.WriteString(w, b.String())
	return err
}

// summary is the one-line summary of check, or of the topic for "" or a
// check its doc gives none: "report " and the check's summary in its doc.
func (t *Topic) summary(check string) string {
	if check == "" {
		return t.Summary
	}
	s := t.doc.summary(check)
	switch {
	case s == "":
		return t.Summary
	case strings.HasPrefix(s, "report "), s[0] < 'a' || s[0] > 'z':
		return s
	}
	return "report " + s
}

// List writes every topic to w, with its summary and checks.
func List(w io.Writer) error {
	ts, err := topics()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(ts))
	width := 0
	for name := range ts {
		names = append(names, name)
		width = max(width, len(name))
	}
	slices.Sort(names)
	var b strings.Builder
	for _, name := range names {
		t := ts[name]
		fmt.Fprintf(&b, "%-*s  %s\n", width, name, t.Summary)
		if len(t.Checks) > 0 {
			fmt.Fprintf(&b, "%-*s  checks: %s\n", width, "", strings.Join(t.Checks, ", "))
		}
	}
	b.WriteString("\nRun gosloplint explain <name>[:<check>] for how to fix a finding, and when an ignore is right.\n")
	_, err = io.WriteString(w, b.String())
	return err
}

// UnknownError is the error of Explain for a target it has no guidance
// for, with the names nearest it.
type UnknownError struct {
	Target  string
	Nearest []string
}

func (e *UnknownError) Error() string {
	return fmt.Sprintf("no analyzer or check %q; nearest: %s", e.Target, strings.Join(e.Nearest, ", "))
}

// nearest are the three names closest to target by edit distance: the
// checks of name when it is a topic, else every topic and check.
func nearest(ts map[string]*Topic, name, target string) []string {
	var all []string
	for n, t := range ts {
		if t := ts[name]; t != nil && n != name {
			continue
		}
		all = append(all, n)
		for _, c := range t.Checks {
			all = append(all, n+":"+c)
		}
	}
	slices.SortFunc(all, func(a, b string) int {
		if d := distance(a, target) - distance(b, target); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return all[:min(3, len(all))]
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			prev, row[j] = row[j], min(row[j]+1, row[j-1]+1, prev+cost)
		}
	}
	return row[len(b)]
}
