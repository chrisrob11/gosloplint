package errtext

import (
	"go/ast"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// stdTexts are texts the standard library's errors carry that no
// errors.New in Go source spells, each with the error that carries it and
// the match to write, its %s the error matched: syscall.Errno texts come
// from a table, the rest from an Error method.
var stdTexts = map[string]struct{ name, match string }{
	"connection refused":               {"syscall.ECONNREFUSED", "errors.Is(%s, syscall.ECONNREFUSED)"},
	"connection reset by peer":         {"syscall.ECONNRESET", "errors.Is(%s, syscall.ECONNRESET)"},
	"broken pipe":                      {"syscall.EPIPE", "errors.Is(%s, syscall.EPIPE)"},
	"no such file or directory":        {"syscall.ENOENT", "errors.Is(%s, fs.ErrNotExist)"},
	"file does not exist":              {"fs.ErrNotExist", "errors.Is(%s, fs.ErrNotExist)"},
	"file exists":                      {"syscall.EEXIST", "errors.Is(%s, fs.ErrExist)"},
	"file already exists":              {"fs.ErrExist", "errors.Is(%s, fs.ErrExist)"},
	"permission denied":                {"fs.ErrPermission", "errors.Is(%s, fs.ErrPermission)"},
	"file already closed":              {"fs.ErrClosed", "errors.Is(%s, fs.ErrClosed)"},
	"use of closed network connection": {"net.ErrClosed", "errors.Is(%s, net.ErrClosed)"},
	"i/o timeout":                      {"a net.Error that timed out", "var ne net.Error; errors.As(%s, &ne) && ne.Timeout()"},
	"context deadline exceeded":        {"context.DeadlineExceeded", "errors.Is(%s, context.DeadlineExceeded)"},
	"context canceled":                 {"context.Canceled", "errors.Is(%s, context.Canceled)"},
	"eof":                              {"io.EOF", "errors.Is(%s, io.EOF)"},
	"unexpected eof":                   {"io.ErrUnexpectedEOF", "errors.Is(%s, io.ErrUnexpectedEOF)"},
}

// env is what a pass knows of the messages it may match against.
type env struct {
	pass *analysis.Pass
	// own maps each normalized message of the package's sentinels to their
	// names.
	own map[string][]string
	// imported are the exported sentinels of the packages it imports.
	imported []imported
	// built is the folded text of the errors the package builds, and
	// formatted the pieces of those built from a format with verbs.
	built, formatted []string
	// module is the built texts of the other packages of its module, read
	// from their facts when first needed.
	module map[*types.Package][]string
	// carriers are the carriers of the package and of its imports.
	carriers []importedCarrier
}

// imported is an exported sentinel of an imported package.
type imported struct {
	pkg *types.Package
	Named
}

func newEnv(pass *analysis.Pass) *env {
	exportBuilders(pass)
	sentinels := Sentinels(pass.Fset, pass.Files, pass.TypesInfo)
	builder := func(fn *types.Func) bool { return isBuilder(pass, fn) }
	e := &env{pass: pass, own: map[string][]string{}}
	e.built, e.formatted = builtTexts(pass.Fset, pass.Files, pass.TypesInfo, builder)
	for _, s := range sentinels {
		e.own[Normalize(s.Message)] = append(e.own[Normalize(s.Message)], s.Name)
	}
	exportMessages(pass, sentinels, e.built)
	for _, c := range carriers(pass.Fset, pass.Files, pass.TypesInfo, pass.Pkg, false) {
		e.carriers = append(e.carriers, importedCarrier{nil, c})
	}
	for _, p := range pass.Pkg.Imports() {
		var m Messages
		if pass.ImportPackageFact(p, &m) {
			for _, s := range m.Sentinels {
				e.imported = append(e.imported, imported{p, s})
			}
			for _, c := range m.Carriers {
				e.carriers = append(e.carriers, importedCarrier{p, c})
			}
		}
	}
	return e
}

// alternative is, for text, the errors that carry it and the match to
// write, its %s the error matched, named as qual names packages; "", ""
// when none does. With std unset: a sentinel of the package, then of an
// import outside the standard library with this message, then the one
// whose message holds text (with minWords in both). With std set: a
// standard library sentinel whose whole message text is (or its message
// past its "pkg: " prefix, for a text past minWords), then stdTexts.
// "out of range" is not strconv.ErrRange, "value out of range".
func (e *env) alternative(text string, qual func(*types.Package) string, std bool) (string, string) {
	if names := e.carrier(text); !std && len(names) > 0 {
		return strings.Join(names, " or "), "errors.Is(%s, " + names[0] + ")"
	}
	norm := Normalize(text)
	if norm == "" {
		return "", ""
	}
	var holding []string
	for _, s := range e.imported {
		if stdPackage(s.pkg) != std {
			continue
		}
		name := qual(s.pkg) + "." + s.Name
		switch msg := Normalize(s.Message); {
		case words(msg) < minWords:
		case msg == norm || std && words(norm) > minWords && strings.TrimPrefix(msg, s.pkg.Name()+": ") == norm:
			return name, "errors.Is(%s, " + name + ")"
		case !std && words(norm) >= minWords && strings.Contains(msg, norm):
			holding = append(holding, name)
		}
	}
	if t, ok := stdTexts[norm]; ok && std {
		return t.name, t.match
	}
	if len(holding) == 1 {
		return holding[0], "errors.Is(%s, " + holding[0] + ")"
	}
	return "", ""
}

// stdPackage reports whether p is of the standard library: the first
// element of its path has no dot.
func stdPackage(p *types.Package) bool {
	first, _, _ := strings.Cut(p.Path(), "/")
	return !strings.Contains(first, ".")
}

// carrier names the sentinels of the package whose message is text, or
// holds it when it is long enough to say something and three sentinels at
// most hold it.
func (e *env) carrier(text string) []string {
	text = Normalize(text)
	if text == "" {
		return nil
	}
	if names := e.own[text]; len(names) > 0 {
		return names
	}
	if len(text) < minText {
		return nil
	}
	var names []string
	for msg, ns := range e.own {
		if strings.Contains(msg, text) {
			names = append(names, ns...)
		}
	}
	if len(names) > 3 {
		return nil
	}
	slices.Sort(names)
	return names
}

// builder names where the module builds text: "this package", or the one
// other package of the module, or of another module of the repository (a
// main module, or one replaced by a directory), that does; "" when none or
// several do, as a text several packages build says nothing of which error
// it is.
func (e *env) builder(text string) string {
	text = fold(text)
	has := func(built []string) bool {
		return slices.ContainsFunc(built, func(p string) bool { return builds(p, text) })
	}
	if has(e.built) || slices.ContainsFunc(e.formatted, func(p string) bool { return wordOf(p, text) }) {
		return "this package"
	}
	if e.module == nil {
		e.module = map[*types.Package][]string{}
		mod := modulePath(e.pass)
		for _, f := range e.pass.AllPackageFacts() {
			if m, ok := f.Fact.(*Messages); ok && (m.Module == mod || m.Local) && len(m.Built) > 0 && f.Package != e.pass.Pkg {
				e.module[f.Package] = m.Built
			}
		}
	}
	var path string
	for p, built := range e.module {
		if !has(built) {
			continue
		}
		if path != "" {
			return ""
		}
		path = p.Path()
	}
	if path == "" {
		return ""
	}
	return "package " + path
}

// qualifier names a package as file f refers to it: by the name it
// imports it under, else by its own name.
func qualifier(f *ast.File) func(*types.Package) string {
	names := map[string]string{}
	for _, spec := range f.Imports {
		if spec.Name != nil && spec.Name.Name != "_" && spec.Name.Name != "." {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil {
				names[path] = spec.Name.Name
			}
		}
	}
	return func(p *types.Package) string {
		if n, ok := names[p.Path()]; ok {
			return n
		}
		return p.Name()
	}
}
