package fileplace

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// offers are the file names the package's findings have told a reader to
// rename to or fold into, by the file told to go there. Each is offered
// once: two files renamed to one name lose the tests of the first, and a
// fold into a file that is itself to go leaves the code nowhere.
type offers struct {
	to   map[string]string // the name offered: the file told to take it
	from map[string]bool   // the files told to go
	// folds are the small files told to fold into a file, in order.
	folds map[string][]*file
}

// take offers name to f, and reports whether it may be followed: no other
// file has it, and neither f nor name is at the other end of an offer.
func (o *offers) take(f *file, name string) bool {
	if by, ok := o.to[name]; ok && by != f.name || o.from[name] || o.to[f.name] != "" {
		return false
	}
	if o.to == nil {
		o.to, o.from = map[string]string{}, map[string]bool{}
	}
	o.to[name], o.from[f.name] = f.name, true
	return true
}

// fold offers g to f, a small file, as take does, but for one thing: several
// small files may go into one g, each told of the one before it, while the
// limit lines hold them all. The text is that other file's note, or, when
// the fold is refused, the move to make first.
func (o *offers) fold(f, g *file, limit int) (string, bool) {
	before := o.folds[g.name]
	if len(before) == 0 {
		if !o.take(f, g.name) {
			return o.first(f, g.name), false
		}
		if o.folds == nil {
			o.folds = map[string][]*file{}
		}
		o.folds[g.name] = []*file{f}
		return "", true
	}
	last, lines := before[len(before)-1].name, g.lines+f.lines
	for _, b := range before {
		lines += b.lines
	}
	if o.to[f.name] != "" || lines > limit {
		return o.first(f, g.name), false
	}
	o.folds[g.name], o.from[f.name] = append(before, f), true
	return ", after " + last + ", which goes there too", true
}

// first names the move to make before f's into name, when take refuses it.
func (o *offers) first(f *file, name string) string {
	switch by := o.to[name]; {
	case by != "":
		return by + " is told to go there too"
	case o.from[name]:
		return name + " is itself told to go"
	}
	return f.name + " is to take the code of " + o.to[f.name]
}

// embedded reports whether a //go:embed line of the package names the file
// called name: its text is data the program reads (a key over the code that
// reads a cache), so a move in or out of it, or a new name, changes what the
// program does or stops its build.
func (p *pkg) embedded(name string) bool {
	return slices.ContainsFunc(p.files, func(g *file) bool {
		return g.hasComment(func(text string) bool {
			args, ok := strings.CutPrefix(text, "//go:embed ")
			return ok && slices.ContainsFunc(strings.Fields(args), func(pat string) bool {
				if s, err := strconv.Unquote(pat); err == nil {
					pat = s
				}
				match, err := path.Match(strings.TrimPrefix(pat, "all:"), name)
				return err == nil && match && strings.HasSuffix(pat, ".go")
			})
		})
	})
}

// embedNote is what to change with f's name or code when the package embeds
// the file; "" when it does not.
func (p *pkg) embedNote(f *file) string {
	if !p.embedded(f.name) {
		return ""
	}
	return "; a //go:embed line names this file: change it too, and check what the program does with the text it embeds"
}

// methodItem reports whether f is one item of a type kept a file per item:
// it holds a method it is named for, and two or more other files of the
// package each hold one of the same type, its name starting with the same
// word, that they are named for, as dcs.go, esc.go and osc.go hold
// Terminal's handleDcs, handleEsc and handleOsc.
func (p *pkg) methodItem(f *file) bool {
	kinds := p.namedMethods(f)
	n := 0
	for _, g := range p.files {
		if g != f && !g.test && !g.exempt() && slices.ContainsFunc(p.namedMethods(g), func(k string) bool { return slices.Contains(kinds, k) }) {
			n++
		}
	}
	return n >= 2
}

// namedMethods are, for each method of f that the rest of whose name f is
// named for, its type and its name's first word: "Terminal.handle".
func (p *pkg) namedMethods(f *file) []string {
	var out []string
	for _, d := range f.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || recvName(fd) == "" {
			continue
		}
		words := lowerWords(fd.Name.Name)
		if len(words) > 1 && strings.Join(words[1:], "") == norm(f.stem) {
			out = append(out, recvName(fd)+"."+words[0])
		}
	}
	return out
}

// sharesDir reports whether f, a file of an external test package, sits
// beside test files of the package itself, whose pass offers them names this
// one does not see.
func (p *pkg) sharesDir(f *file) bool {
	if !strings.HasSuffix(f.ast.Name.Name, "_test") {
		return false
	}
	dir := filepath.Dir(p.path(f))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		if !strings.HasSuffix(e.Name(), "_test.go") {
			return false
		}
		g, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly)
		return err == nil && g.Name.Name != f.ast.Name.Name
	})
}
