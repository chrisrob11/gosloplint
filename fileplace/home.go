package fileplace

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// home is the file a file's code belongs in, and why, for a message.
type home struct {
	f   *file
	why string
}

// homeOf is the one file of the package f's code belongs in, by what the
// code shows: the file declaring the type whose methods f holds; the file
// stem, f's name, says it is a part of (label_command.go for
// label_command_parser.go); the one file that uses what f declares; or, when
// none does, the one file f's code is built on. No home is a generated, test
// or platform file, nor one the move would take past LongLines. The second
// result is false when f has no one home: several files use it, or only
// other packages do.
func (p *pkg) homeOf(f *file, stem string) (home, bool) {
	if p.manyBuilds(f) || p.embedded(f.name) {
		return home{}, false
	}
	fits := func(g *file) bool {
		return g != f && !g.test && !g.exempt() && !g.platform() && !p.embedded(g.name) && f.lines+g.lines <= p.s.longLines()
	}
	if typ, g := p.methodsOnly(f); g != nil {
		return home{g, "the file that declares " + typ}, fits(g)
	}
	if g := p.partOf(stem); g != nil && fits(g) {
		return home{g, "which its name says it is a part of"}, true
	}
	switch users := p.usersOf(f); {
	case len(users) == 1:
		return home{users[0], "the one file that uses it"}, fits(users[0])
	case len(users) > 1:
		return home{}, false
	}
	if base := p.basesOf(f); len(base) == 1 {
		return home{base[0], "whose declarations it is built on"}, fits(base[0])
	}
	return home{}, false
}

// manyBuilds reports whether f is one platform's, or has variants for other
// platforms beside it: files this pass does not read may declare or use what
// f does, so no file it reads can be said to be f's one home.
func (p *pkg) manyBuilds(f *file) bool {
	return f.platform() || p.platformBases[f.base] || p.sharedByVariants(f)
}

// partOf is the non-test file whose name and "_" stem starts with, the
// longest; nil for none, for the package's own file, and for one with a
// family of files named so, whose layout is a file per part.
func (p *pkg) partOf(stem string) *file {
	var best *file
	for _, g := range p.files {
		if !g.test && !p.namedForPackage(g) && strings.HasPrefix(stem, g.stem+"_") && (best == nil || len(g.stem) > len(best.stem)) {
			best = g
		}
	}
	if best == nil || p.prefixed(best.stem) >= minGroup {
		return nil
	}
	return best
}

// methodsOnly returns the type whose methods are all f declares, beside
// unexported helpers, and the file declaring it; nil when there is none.
func (p *pkg) methodsOnly(f *file) (string, *file) {
	typ := ""
	for _, d := range f.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		switch {
		case !ok || fd.Recv == nil && !fd.Name.IsExported():
		case recvName(fd) == "" || typ != "" && typ != recvName(fd):
			return "", nil
		default:
			typ = recvName(fd)
		}
	}
	if len(p.decl[typ]) == 0 {
		return "", nil
	}
	return typ, p.decl[typ][0]
}

// usersOf are the other non-test files of the package that use a
// declaration of f, in order.
func (p *pkg) usersOf(f *file) []*file {
	in := map[*file]bool{}
	for _, d := range f.ast.Decls {
		for _, id := range declIdents(d) {
			maps.Copy(in, p.users()[p.pass.TypesInfo.Defs[id]])
		}
	}
	return slices.DeleteFunc(slices.Clone(p.files), func(g *file) bool { return g == f || !in[g] })
}

// basesOf are the other non-test files of the package whose declarations f
// uses, in order.
func (p *pkg) basesOf(f *file) []*file {
	in := map[string]bool{}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if obj := p.pass.TypesInfo.Uses[id]; obj != nil && obj.Pkg() == p.pass.Pkg && obj.Pos().IsValid() {
				in[p.pass.Fset.Position(obj.Pos()).Filename] = true
			}
		}
		return true
	})
	return slices.DeleteFunc(slices.Clone(p.files), func(g *file) bool { return g == f || g.test || !in[p.path(g)] })
}

// path is f's full name.
func (p *pkg) path(f *file) string { return p.pass.Fset.Position(f.ast.Package).Filename }

// testHome says where the tests of f belong, by the source files whose
// declarations they use: a name for the file, when it tests one source
// file; to split it, when it tests a few. It names a file to fold into only
// where the tests compile and run there as they do now: one of the same
// package clause, neither of the two built under a constraint.
func (p *pkg) testHome(f *file) string {
	srcs := p.testedFiles(f)
	behaviour := "or name it for the behaviour its tests share, in words their names use (retry_test.go for TestRetryAfterReset)"
	switch {
	case len(srcs) == 1:
		for _, name := range p.testFileNames(f, srcs[0]) {
			if p.free(name) && p.offers.take(f, name) {
				return "its tests use " + srcs[0] + ".go alone: rename it " + name + ", " + behaviour
			}
			if i := slices.IndexFunc(p.files, func(g *file) bool { return g.name == name }); i >= 0 &&
				p.files[i].ast.Name.Name == f.ast.Name.Name && !p.files[i].platform() && !f.platform() && p.offers.take(f, name) {
				return "its tests use " + srcs[0] + ".go alone: fold them into " + name + ", " + behaviour
			}
		}
		return "its tests use " + srcs[0] + ".go alone: " + strings.TrimPrefix(behaviour, "or ")
	case len(srcs) > 1 && len(srcs) <= maxSources:
		return "its tests use " + strings.Join(srcs, ".go, ") + ".go: move each test to the test file of the source it is about " +
			"(" + srcs[0] + "_test.go), " + behaviour
	}
	return "name it for the file whose code it tests (foo_test.go, foo_internal_test.go), " + behaviour +
		", or move each test to the test file of the source it is about"
}

// testFileNames are the names a test file of source src may take, in the
// order to try them. An external test file beside the package's own test
// files takes src_external_test.go alone: theirs are offered src_test.go.
func (p *pkg) testFileNames(f *file, src string) []string {
	switch {
	case p.sharesDir(f):
		return []string{src + "_external_test.go"}
	case strings.HasSuffix(f.ast.Name.Name, "_test"):
		return []string{src + "_test.go"}
	}
	return []string{src + "_test.go", src + "_internal_test.go"}
}

// maxSources is the most source files a message names.
const maxSources = 4

// testedFiles are the stems of the source files that declare the functions
// and methods f's code calls, of the package under test.
func (p *pkg) testedFiles(f *file) []string {
	tested := p.testedPkg()
	in := map[string]bool{}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		fn, ok := p.pass.TypesInfo.Uses[id].(*types.Func)
		if !ok || fn.Pkg() != tested {
			return true
		}
		name := p.pass.Fset.Position(fn.Pos()).Filename
		if stem, ok := strings.CutSuffix(name[strings.LastIndexByte(name, '/')+1:], ".go"); ok && !strings.HasSuffix(stem, "_test") {
			in[dropPlatform(stem)] = true
		}
		return true
	})
	return slices.Sorted(maps.Keys(in))
}

// testOnly reports whether f, a non-test file, declares only unexported
// names, and only test files use them: it is test code built into the
// package.
func (p *pkg) testOnly(f *file) bool {
	if len(p.usersOf(f)) > 0 || p.manyBuilds(f) {
		return false
	}
	used := false
	mine := map[types.Object]bool{}
	for _, d := range f.ast.Decls {
		for _, id := range declIdents(d) {
			if id.IsExported() || id.Name == "init" {
				return false
			}
			mine[p.pass.TypesInfo.Defs[id]] = true
		}
	}
	for _, g := range p.files {
		if !g.test {
			continue
		}
		ast.Inspect(g.ast, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && p.pass.TypesInfo.Uses[id] != nil && mine[p.pass.TypesInfo.Uses[id]] {
				used = true
			}
			return !used
		})
	}
	return used
}

// splitFix says where each function of f, a file of several concerns, goes,
// naming up to four that one other file uses.
func (p *pkg) splitFix(f *file) string {
	var moves, full []string
	for _, d := range f.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || len(moves) == maxSources {
			continue
		}
		g := p.callerFile(fd, f)
		switch {
		case g == nil:
		case g.lines+f.lines > p.s.longLines():
			full = append(full, g.name)
		default:
			moves = append(moves, fd.Name.Name+" to "+g.name)
		}
	}
	switch {
	case len(full) > 0 && len(moves) == 0:
		return "split it by what its functions work on, a new file named for each; " + strings.Join(slices.Compact(full), ", ") +
			", which uses them, has no room for them under " + strconv.Itoa(p.s.longLines()) + " lines"
	case len(moves) == 0:
		return "split it by what its functions work on, a file named for each, or rename it for that if it is one thing"
	}
	return "move each function only one file uses into that file (" + strings.Join(moves, ", ") +
		"), and the rest into files named for what they work on"
}

// grabBagFix says what to do with f, a non-test file with a grab-bag name.
func (p *pkg) grabBagFix(f *file) string {
	if p.testOnly(f) {
		if name := f.stem + "_test.go"; p.free(name) && p.offers.take(f, name) {
			return "only the package's tests use it: rename it " + name + ", so that it is not built into the package"
		}
	}
	if iface := p.leadInterface(f); iface != "" {
		if name := p.freeName(f, snake(iface)); name != "" {
			return "rename it " + name + ", for the interface it declares, " + iface + "; a declaration that is not about " + iface +
				" goes to the file of the code that uses it"
		}
	}
	if h, ok := p.homeOf(f, p.concernStem(f)); ok && p.offers.take(f, h.f.name) {
		return "fold it into " + h.f.name + ", " + h.why
	}
	if name := p.freeName(f, p.concernName(f)); name != "" {
		return "rename it for its concern (" + name + ", say); a declaration that is not part of it goes to the file of the code that uses it"
	}
	return p.splitFix(f)
}

// leadInterface is the exported interface f opens with and declares more
// beside, "" if none: what a reader of the package looks for first is no part
// of the file its methods' types come from.
func (p *pkg) leadInterface(f *file) string {
	for _, d := range f.ast.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok {
			return ""
		}
		if g.Tok != token.TYPE {
			continue
		}
		ts := g.Specs[0].(*ast.TypeSpec)
		if _, ok := ts.Type.(*ast.InterfaceType); ok && ts.Name.IsExported() && !f.oneDecl() {
			return ts.Name.Name
		}
		return ""
	}
	return ""
}

// concernStem is f's stem without the grab-bag parts that end it, and with
// the "_" before them: escalate_impl.go is a part of escalate.go.
func (p *pkg) concernStem(f *file) string {
	stem := f.stem
	for {
		i := strings.LastIndexByte(stem, '_')
		if i <= 0 || !slices.Contains(p.s.grabBag(), stem[i+1:]) {
			break
		}
		stem = stem[:i]
	}
	if stem == f.stem {
		return stem
	}
	return stem + "_"
}

// concernName is a name for the one concern of a file named for none: of a
// file of one declaration, that one's; of one whose types all but serve one
// type, that type's; else the longest word that half the functions' names
// share. "" when nothing in the file stands for all of it.
func (p *pkg) concernName(f *file) string {
	var funcs, typeNames []string
	for _, d := range f.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if r := recvName(d); r != "" {
				funcs = append(funcs, r+"_"+d.Name.Name)
			} else {
				funcs = append(funcs, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if ts, ok := s.(*ast.TypeSpec); ok && d.Tok == token.TYPE {
					typeNames = append(typeNames, ts.Name.Name)
				}
			}
		}
	}
	if len(typeNames) == 0 && len(funcs) == 1 && f.oneDecl() {
		return snake(funcs[0])
	}
	if len(typeNames) == 1 {
		serving := 0
		for _, n := range funcs {
			if namesWords(strings.ReplaceAll(n, "_", ""), typeNames[0]) || strings.HasPrefix(n, typeNames[0]+"_") {
				serving++
			}
		}
		if 2*serving >= len(funcs) {
			return snake(typeNames[0])
		}
	}
	return sharedWord(funcs)
}

// sharedWord is the longest word of four letters or more, generic ones
// aside, that two or more and at least half of names hold; "" if none.
func sharedWord(names []string) string {
	count := map[string]int{}
	for _, n := range names {
		words := lowerWords(strings.ReplaceAll(n, "_", ""))
		slices.Sort(words)
		for _, w := range slices.Compact(words) {
			count[w]++
		}
	}
	best := ""
	for w, n := range count {
		if n >= 2 && 2*n >= len(names) && len(w) > 3 && !slices.Contains(genericWords, w) &&
			(len(w) > len(best) || len(w) == len(best) && w < best) {
			best = w
		}
	}
	return best
}

// tinyFix says where the code of f, a small file with no type, goes, and
// false where it has no one home: it is where its users look for it.
func (p *pkg) tinyFix(f *file) (string, bool) {
	if len(f.ast.Decls) == 0 {
		return p.emptyFix(f), true
	}
	h, ok := p.homeOf(f, f.stem)
	if !ok {
		return "", false
	}
	note, ok := p.offers.fold(f, h.f, p.s.longLines())
	if !ok {
		return "its code belongs in " + h.f.name + ", " + h.why + ", but " + note + ": make that move first, then run this check again", true
	}
	return "fold it into " + h.f.name + " (" + strconv.Itoa(h.f.lines) + " lines), " + h.why + note, true
}

// emptyFix says what to do with f, a file that declares nothing. Renamed to
// doc.go it must not overwrite the one there is.
func (p *pkg) emptyFix(f *file) string {
	switch {
	case f.ast.Doc == nil:
		return "it holds no code and no package doc: delete it, after moving any comment worth keeping to the code it is about"
	case p.free("doc.go") && p.offers.take(f, "doc.go"):
		return "it holds only the package doc: rename it doc.go"
	}
	return "it holds only a package doc, and the package has a doc.go: merge what it adds into doc.go and delete it"
}

// declaresMain reports whether f holds a command's main, which a reader
// looks for in a file of its own.
func (f *file) declaresMain() bool {
	return f.ast.Name.Name == "main" && slices.ContainsFunc(f.ast.Decls, func(d ast.Decl) bool {
		fd, ok := d.(*ast.FuncDecl)
		return ok && fd.Recv == nil && fd.Name.Name == "main"
	})
}

// forTools reports whether f holds no code but a line a generator reads: a
// //go:generate command or a +kubebuilder marker.
func (f *file) forTools() bool {
	if slices.ContainsFunc(f.ast.Decls, func(d ast.Decl) bool {
		g, ok := d.(*ast.GenDecl)
		return !ok || g.Tok != token.IMPORT
	}) {
		return false
	}
	return f.hasComment(func(text string) bool {
		return strings.HasPrefix(text, "//go:generate ") || strings.HasPrefix(strings.TrimLeft(text, "/ "), "+kubebuilder:")
	})
}

// embedsNamesake reports whether f embeds a file of its own name, as
// loader.go does loader.mjs: the pair is the layout.
func (f *file) embedsNamesake() bool {
	return f.hasComment(func(text string) bool {
		arg, ok := strings.CutPrefix(text, "//go:embed ")
		if !ok {
			return false
		}
		base := arg[strings.LastIndexByte(arg, '/')+1:]
		stem, _, _ := strings.Cut(base, ".")
		return norm(stem) == norm(f.stem)
	})
}

// hasComment reports whether ok holds for a comment line of f.
func (f *file) hasComment(ok func(string) bool) bool {
	return slices.ContainsFunc(f.ast.Comments, func(cg *ast.CommentGroup) bool {
		return slices.ContainsFunc(cg.List, func(c *ast.Comment) bool { return ok(c.Text) })
	})
}
