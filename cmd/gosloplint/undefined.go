package main

import (
	"bytes"
	"fmt"
	"go/ast"
	gobuild "go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// undefinedName is a compile error for a name the package does not declare,
// as packages prints it.
var undefinedName = regexp.MustCompile(`^(.+\.go):\d+:\d+: undefined: (\w+)$`)

// explainUndefined is line with the cause added when it is a compile error
// for a name that a file beside it declares and this build leaves out;
// line itself otherwise.
func explainUndefined(line string) string {
	m := undefinedName.FindStringSubmatch(line)
	if m == nil {
		return line
	}
	paths, err := filepath.Glob(filepath.Join(filepath.Dir(m[1]), "*.go"))
	if err != nil {
		return line
	}
	for _, path := range paths {
		dir, base := filepath.Split(path)
		if in, err := gobuild.Default.MatchFile(dir, base); err != nil || in {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil || !declares(f, m[2]) {
			continue
		}
		why := "its name"
		if c := buildLine(f); c != "" {
			why = fmt.Sprintf("%q", c)
		}
		return fmt.Sprintf("%s: %s declares it, and %s leaves that file out of this build: give this file the same constraint if it is only for "+
			"that build, else declare %s for this one too; or run gosloplint with the -tags, GOOS or CGO_ENABLED that file needs", line, base, why, m[2])
	}
	return line
}

// declares reports whether f declares name at package level, as a
// function, type, variable or constant.
func declares(f *ast.File, name string) bool {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == name {
				return true
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if s.Name.Name == name {
						return true
					}
				case *ast.ValueSpec:
					for _, id := range s.Names {
						if id.Name == name {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// buildLine is f's //go:build line, or "".
func buildLine(f *ast.File) string {
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, c := range g.List {
			if constraint.IsGoBuild(c.Text) {
				return c.Text
			}
		}
	}
	return ""
}

// lineWriter writes each whole line it is given to w, as edit returns it;
// flush writes a last one that has no newline.
type lineWriter struct {
	w    io.Writer
	edit func(string) string
	part []byte
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.part = append(l.part, p...)
	for {
		i := bytes.IndexByte(l.part, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := string(l.part[:i])
		l.part = l.part[i+1:]
		if _, err := io.WriteString(l.w, l.edit(line)+"\n"); err != nil {
			return len(p), err
		}
	}
}

func (l *lineWriter) flush() error {
	_, err := io.WriteString(l.w, l.edit(strings.TrimSuffix(string(l.part), "\n")))
	l.part = nil
	return err
}
