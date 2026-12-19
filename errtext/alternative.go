package errtext

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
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
	"no such file":                     {"syscall.ENOENT", "errors.Is(%s, fs.ErrNotExist)"},
	"input/output error":               {"syscall.EIO", "errors.Is(%s, syscall.EIO)"},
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

// systemText follows the match on an error of the operating system, whose
// words other programs print too.
const systemText = ", and keep the text match beside it only for an error whose text comes from a subprocess or a remote system, which wraps nothing"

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
// write, its %s the error matched; "", "" when none does. With std unset: a
// sentinel of the package that own allows, then of an import outside the
// standard library with this message, then the one whose message holds
// text. With std set: a standard library sentinel whose whole message text
// is, its "pkg: " prefix aside for a text past minWords, then stdTexts.
func (e *env) alternative(text string, qual func(*types.Package) string, std bool, own func(string) bool) (string, string) {
	names := slices.DeleteFunc(e.carrier(text), func(name string) bool { return !own(name) })
	if !std && len(names) > 0 {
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
		if strings.HasPrefix(t.name, "syscall.") || strings.HasPrefix(t.name, "fs.") {
			return t.name, t.match + systemText
		}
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
		return slices.Clone(names)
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

// builder is where the module builds text, in one literal that holds the
// whole of it: this package, or the one other package of the module, or of
// another module of the repository (a main module, or one replaced by a
// directory), that does; nil when none or several do, as a text several
// packages build says nothing of which error it is.
func (e *env) builder(text string) *types.Package {
	text = fold(text)
	has := func(built []string) bool {
		return slices.ContainsFunc(built, func(p string) bool { return builds(p, text) })
	}
	if has(e.built) || slices.ContainsFunc(e.formatted, func(p string) bool { return wordOf(p, text) }) {
		return e.pass.Pkg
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
	var one *types.Package
	for p, built := range e.module {
		if !has(built) {
			continue
		}
		if one != nil {
			return nil
		}
		one = p
	}
	return one
}

// comesFrom reports whether the error call reads is shown to come from
// where, the package that builds text: each function that may have set it is
// of where, or is of this package and builds text, or calls where, itself
// or through the functions of this package it calls.
func (c *checker) comesFrom(call *ast.CallExpr, where *types.Package, text string) bool {
	from := c.origins(call)
	for _, fn := range from {
		if fn.Pkg() == where && where != c.pass.Pkg {
			continue
		}
		in := built{text: fold(text), seen: map[*types.Func]bool{}, sentinels: map[string]bool{}, pkgs: map[*types.Package]bool{}}
		c.buildsIn(fn, &in)
		if where == c.pass.Pkg && !in.words || where != c.pass.Pkg && !in.pkgs[where] {
			return false
		}
	}
	return len(from) > 0
}

// typedText is the fix for a text an error type of the standard library
// stands behind but a subprocess prints too, so the match stays fragile:
// "no such host", "executable file not found", which a container runtime
// says as well, and "exit status 1", which is also part of "exit status
// 128". "" for any other.
func typedText(src, text string) string {
	norm, match := Normalize(text), ""
	if strings.HasPrefix(norm, "executable file not found") {
		return "exec.ErrNotFound carries this text: where the error is of a program this process starts with os/exec, match it with errors.Is(" +
			src + ", exec.ErrNotFound); where another system reports it (a container runtime, a remote shell), only the text says so: " +
			"keep the match, in one named helper"
	}
	if code, ok := strings.CutPrefix(norm, "exit status "); ok {
		if _, err := strconv.Atoi(code); err == nil {
			match = "var ee *exec.ExitError; errors.As(" + src + ", &ee) && ee.ExitCode() == " + code
		}
	} else if norm == "no such host" {
		match = "var de *net.DNSError; errors.As(" + src + ", &de) && de.IsNotFound"
	}
	if match == "" {
		return ""
	}
	return "an error type carries this: match it with " + match + ", and where its producer wraps the cause, have it wrap with %w, which errors.As needs"
}

// generic are texts of two words that many producers' errors are made of:
// the package's sentinel of the same message is one of many that say it.
var generic = []string{"not found", "already exists", "permission denied", "access denied", "not supported", "not allowed",
	"timed out", "bad request", "invalid argument", "invalid input", "invalid request"}

// ownWording reports whether text, matched in the error call reads, can be
// wording of this module: not when another module's function returned the
// error. A text under minWords is the words of many producers ("not found",
// "string"): it is the package's own only when it is the error's whole
// text, a code (budget_exhausted), or the whole message of one of the
// package's sentinels and not a generic one; or when each function the
// error may come from builds it. sentinel reports whether the error may be
// the package's sentinel of a name.
func (c *checker) ownWording(call *ast.CallExpr, text string) (own bool, sentinel func(string) bool) {
	none := func(string) bool { return false }
	if c.foreign(c.originFunc(call)) {
		return false, none
	}
	norm := Normalize(text)
	if n := words(text); n >= minWords || !c.partial || n == 1 && strings.ContainsAny(fold(text), "_-./") ||
		n > 1 && len(c.own[norm]) > 0 && !slices.Contains(generic, norm) {
		return true, func(string) bool { return true }
	}
	from := c.origins(call)
	if len(from) == 0 {
		return false, none
	}
	names := map[string]bool{}
	own = true
	for _, fn := range from {
		in := built{text: fold(text), seen: map[*types.Func]bool{}, sentinels: map[string]bool{}, pkgs: map[*types.Package]bool{}}
		c.buildsIn(fn, &in)
		own = own && (in.words || len(in.sentinels) > 0)
		maps.Copy(names, in.sentinels)
	}
	return own, func(name string) bool { return own && names[name] }
}

// built is what buildsIn finds of text in the functions it has seen: whether
// one builds an error with it, the sentinels holding it they use, and the
// packages whose functions returning an error they call.
type built struct {
	text      string
	seen      map[*types.Func]bool
	words     bool
	sentinels map[string]bool
	pkgs      map[*types.Package]bool
}

// origins is the functions whose calls last set the error call reads: one
// for a local, and for a parameter one for each call of its function in
// the package. nil when one of them is unknown.
func (c *checker) origins(call *ast.CallExpr) []*types.Func {
	if fn := c.originFunc(call); fn != nil {
		return []*types.Func{fn}
	}
	info := c.pass.TypesInfo
	v := varOf(info, call.Fun.(*ast.SelectorExpr).X)
	if v == nil || c.fn == nil {
		return nil
	}
	self, ok := info.Defs[c.fn.Name].(*types.Func)
	if !ok {
		return nil
	}
	at := -1
	for i := range self.Signature().Params().Len() {
		if self.Signature().Params().At(i) == v {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	var out []*types.Func
	known := true
	for _, f := range c.pass.Files {
		for _, d := range f.Decls {
			ast.Inspect(d, func(n ast.Node) bool {
				cl, ok := n.(*ast.CallExpr)
				if !ok || len(cl.Args) <= at {
					return known
				}
				if fn, ok := typeutil.Callee(info, cl).(*types.Func); !ok || fn != self {
					return known
				}
				var from *types.Func
				if inner, ok := ast.Unparen(cl.Args[at]).(*ast.CallExpr); ok {
					from, _ = typeutil.Callee(info, inner).(*types.Func)
				} else if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
					from = c.lastSet(varOf(info, cl.Args[at]), fd.Body, cl.Pos())
				}
				known = known && from != nil
				out = append(out, from)
				return known
			})
		}
	}
	if !known {
		return nil
	}
	return out
}

// buildsIn adds to in what fn, of the package, and the functions of it that
// fn calls do with in's text.
func (c *checker) buildsIn(fn *types.Func, in *built) {
	if fn == nil || fn.Pkg() != c.pass.Pkg || in.seen[fn] {
		return
	}
	in.seen[fn] = true
	info := c.pass.TypesInfo
	d := c.declOf(fn)
	if d == nil || d.Body == nil {
		return
	}
	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			v, ok := info.Uses[n].(*types.Var)
			if !ok || v.Parent() != c.pass.Pkg.Scope() {
				break
			}
			for msg, names := range c.own {
				if slices.Contains(names, v.Name()) && wordOf(msg, in.text) {
					in.sentinels[v.Name()] = true
				}
			}
		case *ast.CallExpr:
			callee, ok := typeutil.Callee(info, n).(*types.Func)
			if !ok {
				break
			}
			if r := callee.Signature().Results(); r.Len() > 0 && types.Implements(r.At(r.Len()-1).Type(), errorType) {
				in.pkgs[callee.Pkg()] = true
			}
			if returnsAnError(callee.Signature()) {
				for _, a := range n.Args {
					if tv := info.Types[a]; tv.Value != nil && tv.Value.Kind() == constant.String {
						in.words = in.words || slices.ContainsFunc(pieces(constant.StringVal(tv.Value)), func(p string) bool { return wordOf(p, in.text) })
					}
				}
			}
			c.buildsIn(callee, in)
		}
		return true
	})
}

// declOf is fn's declaration in the package's files, or nil.
func (c *checker) declOf(fn *types.Func) *ast.FuncDecl {
	for _, f := range c.pass.Files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && c.pass.TypesInfo.Defs[fd.Name] == fn.Origin() {
				return fd
			}
		}
	}
	return nil
}

// foreign reports whether fn, whose call returned an error, is of another
// module and hands back its own errors: not an interface's method, which
// this module may implement, nor one that runs this module's code (it takes
// a func, or is an Execute, Wait or Do) and returns what that returned.
func (c *checker) foreign(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg() == c.pass.Pkg || modulePath(c.pass) == "" {
		return false
	}
	path, mod := fn.Pkg().Path(), modulePath(c.pass)
	if path == mod || strings.HasPrefix(path, mod+"/") {
		return false
	}
	var m Messages
	if c.pass.ImportPackageFact(fn.Pkg(), &m) && m.Local {
		return false
	}
	sig := fn.Signature()
	if sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return false
	}
	for p := range sig.Params().Variables() {
		if _, ok := p.Type().Underlying().(*types.Signature); ok {
			return false
		}
	}
	return !slices.ContainsFunc([]string{"Execute", "Wait", "Do"}, func(w string) bool { return strings.HasPrefix(fn.Name(), w) })
}

// returnedBy is the package-level error variables returned by the branch a
// match at pos guards (the body of the if, the case, or a case of the
// switch it decides), by name as the file writes them.
func (c *checker) returnedBy(pos token.Pos) map[string]bool {
	out := map[string]bool{}
	if c.fn == nil || c.fn.Body == nil {
		return out
	}
	collect := func(body []ast.Stmt) {
		for _, s := range body {
			ast.Inspect(s, func(n ast.Node) bool {
				r, ok := n.(*ast.ReturnStmt)
				if !ok {
					return true
				}
				ast.Inspect(r, func(n ast.Node) bool {
					e, ok := n.(ast.Expr)
					if !ok {
						return true
					}
					v := varOf(c.pass.TypesInfo, e)
					if v == nil || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() || !types.Implements(v.Type(), errorType) {
						return true
					}
					out[types.ExprString(e)] = true
					return false
				})
				return false
			})
		}
	}
	ast.Inspect(c.fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt:
			if n.Cond.Pos() <= pos && pos < n.Cond.End() {
				collect(n.Body.List)
			}
		case *ast.SwitchStmt:
			for _, cl := range n.Body.List {
				cc := cl.(*ast.CaseClause)
				if n.Switch == pos || len(cc.List) > 0 && cc.List[0].Pos() <= pos && pos < cc.Colon {
					collect(cc.Body)
				}
			}
		}
		return true
	})
	return out
}

// translates reports whether the branch the match guards returns a sentinel
// of the package whose message holds text: it turns another producer's
// wording into that sentinel, which the error matched is not yet.
func (c *checker) translates(text string) bool {
	return slices.ContainsFunc(c.carrier(text), func(name string) bool { return c.returned[name] })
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
