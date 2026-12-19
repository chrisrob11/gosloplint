package steer

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/types"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/camel"
	"github.com/chrisrob11/gosloplint/internal/header"
)

const (
	msgTwin  = "%s only calls %s with its own parameters: export the one function instead of keeping two names for it"
	msgAlias = "%s only calls %s, of the same signature, with its own parameters: call the original; " +
		"a second name for one function is two things to keep in step"
	msgAliasAsks = "%s only calls %s, of the same signature, with its own parameters: call the original; " +
		"a second name for one function is two things to keep in step. If %s asks a question of its own, which only shares today's answer, " +
		"keep it and say so in a comment inside its body"
	msgAliasExport = "%s only calls the unexported %s, of the same signature, with its own parameters: " +
		"rename %s to %s and delete the wrapper; a second name for one function is two things to keep in step"
	msgAliasUnused = "%s only calls the unexported %s, of the same signature, with its own parameters, and no other package of the module " +
		"names %s: delete it and call %s; a second name for one function is two things to keep in step"
	msgAliasOwnName = "%s only calls the unexported %s, of the same signature, with its own parameters, and %s has other callers here: " +
		"keep the one name that says what it does, either by exporting %s under its own name or by renaming it to %s, and delete the other; " +
		"a second name for one function is two things to keep in step"
)

// forwarder finds the package's forwarding functions: each a function or
// method whose whole body is one call, passing its parameters through
// unchanged and in order, to a package-level function from a function, or
// to a method of the same receiver, not promoted, from a method, of an
// identical signature as the call instantiates it.
type forwarder struct {
	c *checker
	// asValue are the functions used as values outside test files.
	asValue map[*types.Func]bool
	// decls are the package's function declarations, each in fileOf.
	decls  map[*types.Func]*ast.FuncDecl
	fileOf map[*ast.FuncDecl]*ast.File
	// linknamed are the names a //go:linkname directive of the package
	// names locally.
	linknamed map[string]bool
	// callCount is how many calls of each function the package's files,
	// tests included, make; nil until read.
	callCount map[*types.Func]int
}

// forwarding is one forwarder found: fn, declared by decl, calls callee.
type forwarding struct {
	decl       *ast.FuncDecl
	fn, callee *types.Func
}

func newForwarder(c *checker) *forwarder {
	fw := &forwarder{c: c, asValue: usedAsValue(c.pass, false), decls: map[*types.Func]*ast.FuncDecl{}, fileOf: map[*ast.FuncDecl]*ast.File{},
		linknamed: map[string]bool{}}
	for _, f := range c.pass.Files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fn, ok := c.pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					fw.decls[fn] = fd
					fw.fileOf[fd] = f
				}
			}
		}
		for _, g := range f.Comments {
			for _, cm := range g.List {
				if fields := strings.Fields(cm.Text); len(fields) > 1 && fields[0] == "//go:linkname" {
					fw.linknamed[fields[1]] = true
				}
			}
		}
	}
	return fw
}

// run reports twin-wrapper and alias over the package's non-test,
// non-generated files.
func (fw *forwarder) run() {
	c := fw.c
	forked := header.Forked(c.pass.Pkg.Path(), c.pass.Files)
	for _, f := range c.pass.Files {
		name := c.pass.Fset.Position(f.Pos()).Filename
		if ast.IsGenerated(f) || strings.HasSuffix(name, "_test.go") || forked || header.FromGo(f, name) || fw.surface(f) {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			g, ok := fw.forwarding(fd)
			if !ok || fw.kept(g) || explained(f, fd) {
				continue
			}
			wrapper := funcName(fd)
			callee := strings.TrimSuffix(wrapper, fd.Name.Name) + g.callee.Name()
			switch {
			case g.twin():
				c.report(fd.Name, TwinWrapper, fmt.Sprintf(msgTwin, wrapper, callee))
			case fw.family(fd), fw.modes(g):
			case g.fn.Exported() && !g.callee.Exported() && fw.calls(g.callee) > 1+aliasCallers:
				// The unexported name is the package's own word for it,
				// used throughout; the export is its API name.
			case sameAnswer(g):
			case g.fn.Exported() && !g.callee.Exported():
				c.report(fd.Name, Alias, fw.exportFix(g, wrapper, callee))
			case predicate(g.fn):
				c.report(fd.Name, Alias, fmt.Sprintf(msgAliasAsks, wrapper, callee, fd.Name.Name))
			default:
				c.report(fd.Name, Alias, fmt.Sprintf(msgAlias, wrapper, callee))
			}
		}
	}
}

// surfaceFuncs is the fewest functions that make a file a surface.
const surfaceFuncs = 4

// surface reports whether f is the package's exported surface, kept in one
// place: every function in it is exported, and one call of an unexported
// function or method of the package, some with arguments of their own. The
// file is then the list of what other code may use.
func (fw *forwarder) surface(f *ast.File) bool {
	n := 0
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if !fd.Name.IsExported() || fd.Body == nil || len(fd.Body.List) != 1 {
			return false
		}
		call := soleCall(fd.Body.List[0])
		if call == nil {
			return false
		}
		callee, ok := typeutil.Callee(fw.c.pass.TypesInfo, call).(*types.Func)
		if !ok || callee.Pkg() != fw.c.pass.Pkg || callee.Exported() {
			return false
		}
		n++
	}
	return n >= surfaceFuncs
}

// exportFix is the message for an exported wrapper of an unexported
// function: delete the wrapper when no other package of the module names it
// and none outside can, else keep one exported name, which is the author's
// choice where other functions call the callee by its own.
func (fw *forwarder) exportFix(g forwarding, wrapper, callee string) string {
	c := fw.c
	name := c.pass.Pkg.Path() + "." + g.fn.Name()
	if g.decl.Recv != nil {
		name = "." + g.fn.Name()
	}
	if used, known := c.namedElsewhere(name); known && !used && !c.importable() {
		return fmt.Sprintf(msgAliasUnused, wrapper, callee, g.fn.Name(), g.callee.Name())
	}
	if fw.calls(g.callee) > 1 {
		return fmt.Sprintf(msgAliasOwnName, wrapper, callee, g.callee.Name(), g.callee.Name(), g.fn.Name())
	}
	return fmt.Sprintf(msgAliasExport, wrapper, callee, g.callee.Name(), g.fn.Name())
}

// sameAnswer reports whether g's functions are two exported questions of
// policy, the wrapper a Can, May, Should or Needs of no parameters returning
// one bool (CanRemoveAll and CanFactoryReset): they share today's answer,
// not their meaning. An Is or Has asks a fact, and one fact needs one name.
func sameAnswer(g forwarding) bool {
	sig := g.fn.Signature()
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), types.Typ[types.Bool]) ||
		!g.callee.Exported() {
		return false
	}
	words := camel.Words(g.fn.Name())
	return len(words) > 1 && slices.Contains([]string{"can", "may", "should", "needs"}, strings.ToLower(words[0]))
}

// aliasCallers is how many callers besides the wrapper an unexported
// function may have and still take the exported name: past it, renaming
// it rewrites the package's own word for the thing.
const aliasCallers = 2

// calls is how many calls of fn the package's files make.
func (fw *forwarder) calls(fn *types.Func) int {
	if fw.callCount == nil {
		fw.callCount = map[*types.Func]int{}
		for _, f := range fw.c.pass.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if callee, ok := typeutil.Callee(fw.c.pass.TypesInfo, call).(*types.Func); ok {
						fw.callCount[callee.Origin()]++
					}
				}
				return true
			})
		}
	}
	return fw.callCount[fn.Origin()]
}

// twin reports whether g's callee is named for it with the first letter
// lowercased, Fail and fail, so g is exported.
func (g forwarding) twin() bool {
	name := g.fn.Name()
	r, size := utf8.DecodeRuneInString(name)
	return g.callee.Name() == string(unicode.ToLower(r))+name[size:]
}

// kept reports whether the second name has a job its source shows: the
// wrapper is a func init, which runs itself; either function is used as a
// value outside test files or named by //go:linkname; either says
// //go:noinline; the wrapper's doc has a Deprecated: paragraph or it is a
// method an interface names; the callee has no body (assembly), is
// recursive, sits in a file with a //go:build line, or is declared again in
// a file the build leaves out. Each makes the wrapper the one stable name.
func (fw *forwarder) kept(g forwarding) bool {
	callee := g.callee.Origin()
	cd := fw.decls[callee]
	switch {
	case g.decl.Recv == nil && g.decl.Name.Name == "init",
		fw.asValue[g.fn], fw.asValue[callee],
		fw.linknamed[g.fn.Name()], fw.linknamed[callee.Name()],
		noinline(g.decl), noinline(cd),
		deprecated(g.decl),
		g.decl.Recv != nil && fw.c.namesMethod(g.fn),
		cd.Body == nil,
		fw.recursive(callee, cd),
		constrained(fw.fileOf[cd]),
		fw.c.otherFiles().funcs[funcName(cd)]:
		return true
	}
	return false
}

// family reports whether fd is one of a family of constructors or
// helpers named in parallel, of three words or more, whose sibling (its
// name with one word
// swapped: NewRedisWebhookIPRateLimiter for NewMemoryWebhookIPRateLimiter)
// is one call that adapts its arguments rather than forwards them. The
// wrapper keeps the family's call sites symmetric.
func (fw *forwarder) family(fd *ast.FuncDecl) bool {
	words := camel.Words(fd.Name.Name)
	if len(words) < 3 {
		return false
	}
	for _, sd := range fw.decls {
		if sd == fd || (sd.Recv == nil) != (fd.Recv == nil) || funcName(sd) == funcName(fd) ||
			strings.TrimSuffix(funcName(sd), sd.Name.Name) != strings.TrimSuffix(funcName(fd), fd.Name.Name) {
			continue
		}
		if !oneWordApart(words, camel.Words(sd.Name.Name)) || sd.Body == nil || len(sd.Body.List) != 1 || soleCall(sd.Body.List[0]) == nil {
			continue
		}
		if _, forwards := fw.forwarding(sd); !forwards {
			return true
		}
	}
	return false
}

// modes reports whether g's callee is the core of several named modes: some
// other function of the package is one call of it too, passing its own
// parameters and a constant, nil or literal for the rest
// (revokeAndRemoveMember passing revokeMember a nil where
// revokeAndDemoteToGuest passes on guestProjects). The names say which mode
// a caller asks for, and the core's arguments alone do not.
func (fw *forwarder) modes(g forwarding) bool {
	for fn, d := range fw.decls {
		if fn == g.fn || d.Body == nil || len(d.Body.List) != 1 {
			continue
		}
		call := soleCall(d.Body.List[0])
		if call == nil {
			continue
		}
		if callee, ok := typeutil.Callee(fw.c.pass.TypesInfo, call).(*types.Func); !ok || callee.Origin() != g.callee.Origin() {
			continue
		}
		own := fn.Signature().Params()
		passed, filled := 0, 0
		for _, a := range call.Args {
			a = ast.Unparen(a)
			tv := fw.c.pass.TypesInfo.Types[a]
			_, lit := a.(*ast.CompositeLit)
			if id, ok := a.(*ast.Ident); ok && fw.c.pass.TypesInfo.Uses[id].Parent() == fw.c.pass.TypesInfo.Scopes[d.Type] && !tv.IsNil() {
				passed++
			} else if tv.IsNil() || tv.Value != nil || lit {
				filled++
			}
		}
		if filled > 0 && passed == own.Len() && passed+filled == len(call.Args) {
			return true
		}
	}
	return false
}

// predicate reports whether fn's one result is a bool.
func predicate(fn *types.Func) bool {
	r := fn.Signature().Results()
	return r.Len() == 1 && types.Identical(r.At(0).Type().Underlying(), types.Typ[types.Bool])
}

// oneWordApart reports whether a and b differ in exactly one word.
func oneWordApart(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
		}
	}
	return diff == 1
}

// forwarding is fd as a forwarding function, if it is one.
func (fw *forwarder) forwarding(fd *ast.FuncDecl) (forwarding, bool) {
	info := fw.c.pass.TypesInfo
	if fd.Body == nil || len(fd.Body.List) != 1 {
		return forwarding{}, false
	}
	call := soleCall(fd.Body.List[0])
	fn, ok := info.Defs[fd.Name].(*types.Func)
	if call == nil || !ok {
		return forwarding{}, false
	}
	callee, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok || callee.Pkg() != fw.c.pass.Pkg {
		return forwarding{}, false
	}
	sig := fn.Signature()
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		if sig.Recv() != nil || callee.Signature().Recv() != nil {
			return forwarding{}, false
		}
	case *ast.SelectorExpr:
		x, ok := ast.Unparen(fun.X).(*ast.Ident)
		if sig.Recv() == nil || !ok || info.Uses[x] != sig.Recv() || len(info.Selections[fun].Index()) != 1 {
			return forwarding{}, false
		}
	default:
		return forwarding{}, false
	}
	// The callee's type as this call instantiates it, in the wrapper's own
	// type parameters, if it has any.
	target, ok := info.TypeOf(call.Fun).(*types.Signature)
	if !ok || !sameSignature(sig, target) || !fw.passesParams(sig, call) {
		return forwarding{}, false
	}
	return forwarding{decl: fd, fn: fn, callee: callee}, true
}

// sameSignature reports whether a and b take and return identical types,
// receivers and type parameter lists aside; passesParams checks that both
// are variadic or neither.
func sameSignature(a, b *types.Signature) bool {
	return types.Identical(a.Params(), b.Params()) && types.Identical(a.Results(), b.Results())
}

// soleCall is the call s is, as an expression statement or the one result
// of a return; nil for anything else.
func soleCall(s ast.Stmt) *ast.CallExpr {
	var e ast.Expr
	switch s := s.(type) {
	case *ast.ExprStmt:
		e = s.X
	case *ast.ReturnStmt:
		if len(s.Results) != 1 {
			return nil
		}
		e = s.Results[0]
	}
	call, _ := ast.Unparen(e).(*ast.CallExpr)
	return call
}

// passesParams reports whether call's arguments are sig's parameters, each
// named as itself, in order, a variadic one spread. The call type-checked
// against an identical signature, so it has no more arguments than sig has
// parameters.
func (fw *forwarder) passesParams(sig *types.Signature, call *ast.CallExpr) bool {
	params := sig.Params()
	if call.Ellipsis.IsValid() != sig.Variadic() {
		return false
	}
	for i, a := range call.Args {
		id, ok := ast.Unparen(a).(*ast.Ident)
		if !ok || fw.c.pass.TypesInfo.Uses[id] != params.At(i) {
			return false
		}
	}
	return true
}

// recursive reports whether fn's body d calls fn.
func (fw *forwarder) recursive(fn *types.Func, d *ast.FuncDecl) bool {
	found := false
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if callee, ok := typeutil.Callee(fw.c.pass.TypesInfo, call).(*types.Func); ok && callee.Origin() == fn {
				found = true
			}
		}
		return !found
	})
	return found
}

// noinline reports whether d's doc holds a //go:noinline directive.
func noinline(d *ast.FuncDecl) bool {
	if d.Doc == nil {
		return false
	}
	for _, cm := range d.Doc.List {
		if strings.TrimSpace(cm.Text) == "//go:noinline" {
			return true
		}
	}
	return false
}

// deprecated reports whether d's doc has a paragraph starting Deprecated:,
// the form go doc and gopls recognise.
func deprecated(d *ast.FuncDecl) bool {
	if d.Doc == nil {
		return false
	}
	for para := range strings.SplitSeq(d.Doc.Text(), "\n\n") {
		if strings.HasPrefix(para, "Deprecated: ") {
			return true
		}
	}
	return false
}

// constrained reports whether f has a //go:build line.
func constrained(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, cm := range g.List {
			if constraint.IsGoBuild(cm.Text) {
				return true
			}
		}
	}
	return false
}

// explained reports whether fd's body holds a comment: one saying why a
// second name forwards to the first, as Go's testenv says HasGoRun and
// HasGoBuild are "for now" the same, so two capabilities keep two names.
func explained(f *ast.File, fd *ast.FuncDecl) bool {
	return fd.Body != nil && slices.ContainsFunc(f.Comments, func(cg *ast.CommentGroup) bool {
		return fd.Body.Lbrace < cg.Pos() && cg.End() < fd.Body.Rbrace
	})
}
