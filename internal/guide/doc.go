package guide

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// doc is one markdown doc, split at its headings.
type doc struct {
	path  string
	lines []string
	heads []*heading
}

// heading is a heading of a doc and the section under it.
type heading struct {
	level int
	text  string
	// anchor is the id GitHub gives the heading.
	anchor string
	// parent is the text of the level-2 heading a deeper one sits under.
	parent string
	// start is the heading's line, end the first line after its section.
	start, end int
	// names are the checks the heading names.
	names []string
}

var codeSpan = regexp.MustCompile("`([^`]+)`")

// parse splits text, the doc at path, at its headings, skipping fenced code.
func parse(path, text string) *doc {
	d := &doc{path: path, lines: strings.Split(strings.TrimRight(text, "\n"), "\n")}
	seen := map[string]int{}
	fence, parent := false, ""
	for i, l := range d.lines {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		level := len(l) - len(strings.TrimLeft(l, "#"))
		if fence || level == 0 || level > 6 || !strings.HasPrefix(l[level:], " ") {
			continue
		}
		h := &heading{level: level, text: strings.TrimSpace(l[level:]), start: i, end: len(d.lines)}
		h.anchor = slug(h.text)
		if n := seen[h.anchor]; n > 0 {
			h.anchor += "-" + strconv.Itoa(n)
		}
		seen[slug(h.text)]++
		if level == 2 {
			parent = h.text
		} else if level > 2 {
			h.parent = parent
		}
		h.names = names(h.text)
		d.heads = append(d.heads, h)
	}
	for i, h := range d.heads {
		for _, next := range d.heads[i+1:] {
			if next.level <= h.level {
				h.end = next.start
				break
			}
		}
	}
	return d
}

// names are the checks a heading names: the last word of each code span,
// as in "`returns-any`" or "`gosloplint exp drift`", else the one word
// before a colon, as in "dup: one sentinel message in two packages".
func names(text string) []string {
	var out []string
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		if f := strings.Fields(m[1]); len(f) > 0 {
			out = append(out, f[len(f)-1])
		}
	}
	if before, _, ok := strings.Cut(text, ":"); len(out) == 0 && ok && !strings.ContainsAny(before, " \t") {
		out = append(out, before)
	}
	return out
}

// slug is the anchor GitHub gives a heading of text, before it numbers
// repeats: lower case, with each space a hyphen and every other rune but
// letters, digits, hyphens and underscores dropped.
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// check is the section about check, the one under "How to fix" when there
// are several; nil when no heading names it.
func (d *doc) check(check string) *heading {
	var found *heading
	for _, h := range d.heads {
		if !slices.Contains(h.names, check) {
			continue
		}
		if h.parent == fixHeading {
			return h
		}
		if found == nil {
			found = h
		}
	}
	return found
}

// section is the level-2 section headed text, nil when there is none.
func (d *doc) section(text string) *heading {
	for _, h := range d.heads {
		if h.level == 2 && h.text == text {
			return h
		}
	}
	return nil
}

// text is h's section, its heading included.
func (d *doc) text(h *heading) string {
	return strings.TrimSpace(strings.Join(d.lines[h.start:h.end], "\n")) + "\n"
}

// body is the doc without its title.
func (d *doc) body() string {
	start := 0
	if len(d.heads) > 0 && d.heads[0].level == 1 {
		start = d.heads[0].start + 1
	}
	return strings.TrimSpace(strings.Join(d.lines[start:], "\n")) + "\n"
}

// title is the text of the doc's first heading.
func (d *doc) title() string {
	if len(d.heads) == 0 {
		return ""
	}
	return d.heads[0].text
}
