package main

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"
)

// todoMarker is a comment line opening a TODO, FIXME, XXX or HACK note.
var todoMarker = regexp.MustCompile(`^(TODO|FIXME|XXX|HACK)([(:]|\s|$)`)

// orphanTodos is the orphantodo findings of units: a note whose text, up
// to the next note of its comment group, holds no match of ref.
func orphanTodos(units []fileUnit, ref *regexp.Regexp) []expFinding {
	var out []expFinding
	for _, u := range units {
		for _, cg := range u.file.Comments {
			for _, n := range todoNotes(cg) {
				if ref.MatchString(n.text) {
					continue
				}
				msg := n.marker + " with no tracking reference: cite an issue (#123), a URL or a tracker ID"
				if f, ok := u.finding(orphantodoName, n.pos, msg); ok {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// todoNote is one note of a comment group: its marker, where its line
// starts, and its text through the line before the next note.
type todoNote struct {
	marker string
	pos    token.Pos
	text   string
}

// todoNotes is the notes of cg, each a line whose text, past the comment
// markers and spaces, opens with a marker.
func todoNotes(cg *ast.CommentGroup) []todoNote {
	var out []todoNote
	for _, c := range cg.List {
		offset := 0
		for _, line := range strings.SplitAfter(c.Text, "\n") {
			start := offset
			offset += len(line)
			trimmed := strings.TrimLeft(line, "/*\t ")
			if m := todoMarker.FindStringSubmatch(trimmed); m != nil {
				out = append(out, todoNote{marker: m[1], pos: c.Pos() + token.Pos(start+len(line)-len(trimmed)), text: trimmed})
				continue
			}
			if len(out) > 0 {
				out[len(out)-1].text += line
			}
		}
	}
	return out
}
