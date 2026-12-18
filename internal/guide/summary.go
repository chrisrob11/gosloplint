package guide

import (
	"regexp"
	"strings"
)

// item is one bullet of a doc's lists, its continuation lines joined on.
type item struct {
	indent int
	text   string
	// parent is the bullet a nested one sits under, nil at the top.
	parent *item
}

// tableRow matches a row of a table of checks, "| `name` | text |", where
// name may carry its analyzer, as in "dupl:test".
var tableRow = regexp.MustCompile("^\\| `([^`]+)` \\| ([^|]*)\\|")

// items are the bullets of d, outside fenced code.
func (d *doc) items() []*item {
	var out []*item
	var open []*item
	fence := false
	for _, l := range d.lines {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		trimmed := strings.TrimLeft(l, " ")
		indent := len(l) - len(trimmed)
		switch {
		case fence || strings.TrimSpace(l) == "":
			open = nil
		case strings.HasPrefix(trimmed, "- "):
			for len(open) > 0 && open[len(open)-1].indent >= indent {
				open = open[:len(open)-1]
			}
			it := &item{indent: indent, text: trimmed[2:]}
			if len(open) > 0 {
				it.parent = open[len(open)-1]
			}
			open = append(open, it)
			out = append(out, it)
		case len(open) > 0 && indent > open[len(open)-1].indent:
			last := open[len(open)-1]
			last.text += " " + trimmed
		default:
			open = nil
		}
	}
	return out
}

// summary is a one-line summary of check from d: the text after its
// heading's colon ("### `dup`: one sentinel message in two packages"),
// else from its entry in a list of checks, else from its row in a table of
// checks; "" if there is none. An entry is a bullet opening with the check
// ("- `history`: a comment ...", or, under a bullet naming what is
// reported, "- `background-init` in `init`") or ending with it ("-
// `ctx.Value` outside an accessor: `value-outside-accessor`").
func (d *doc) summary(check string) string {
	if h := d.check(check); h != nil {
		if _, after, ok := strings.Cut(h.text, ": "); ok {
			return firstClause(after)
		}
	}
	span := "`" + check + "`"
	for _, it := range d.items() {
		if rest, ok := strings.CutPrefix(it.text, span); ok {
			if strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, ":") {
				_, rest, _ = strings.Cut(rest, ": ")
				return firstClause(rest)
			}
			if it.parent != nil {
				rest = strings.TrimSuffix(firstClause(it.parent.text), ":") + rest
			}
			return firstClause(rest)
		}
		for _, end := range []string{";", ".", ",", ""} {
			if desc, ok := strings.CutSuffix(it.text, ": "+span+end); ok {
				return firstClause(desc)
			}
		}
	}
	for _, l := range d.lines {
		if m := tableRow.FindStringSubmatch(l); m != nil && (m[1] == check || strings.HasSuffix(m[1], ":"+check)) {
			return firstClause(m[2])
		}
	}
	return ""
}

// firstClause is text up to its first sentence or clause break, without
// its code spans' backticks.
func firstClause(text string) string {
	text = strings.TrimSpace(text)
	for _, sep := range []string{". ", "; ", ": ", " ("} {
		if i := strings.Index(text, sep); i > 0 {
			text = text[:i]
		}
	}
	return strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(text), "`", ""), ".;:")
}
