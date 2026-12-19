package fileplace

import (
	"errors"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// testSuffixes are the suffixes a test file's stem may add to the name of
// the source file it tests.
var testSuffixes = []string{"_internal", "_integration", "_external", "_bench", "_fuzz", "_example", "_fake"}

// harnessStems are the stems of the non-test files a directory of tests
// keeps beside them: a doc, shared utilities, a harness. A directory whose
// non-test files all have one is a test suite (etcd's tests/e2e, with
// doc.go and utils.go), whose test files name what they exercise.
var harnessStems = []string{"doc", "harness", "util", "utils", "helper", "helpers", "testutil", "testutils", "common",
	"framework", "setup", "fixture", "fixtures", "env"}

// testStems are the test file stems Go names by convention rather than for
// a source file: examples (also example_*_test.go), exports for an external
// test, TestMain, and a kind of test that spans the package's files:
// benchmarks, fuzz targets, integration and end-to-end tests, a test suite.
var testStems = []string{"example", "export", "main", "testmain", "bench", "benchmark", "fuzz", "integration", "e2e", "suite"}

// method is one method declaration and the file it is in.
type method struct {
	f    *file
	decl *ast.FuncDecl
}

// pkg is one pass's files, indexed by where each type and method sits.
type pkg struct {
	pass    *analysis.Pass
	s       Settings
	name    string // the package clause, without _test
	dirName string // the directory's base name
	files   []*file
	decl    map[string][]*file
	spec    map[string]*ast.TypeSpec
	methods map[string][]method
	types   []string // the type names, in declaration order
	// testedNames memoises testedNames.
	testedMemo []string
	// sources are the norm'd stems of the directory's non-test .go files,
	// read from the directory, so an external test package sees them.
	sources map[string]bool
	// testsOf are the norm'd stems of the directory's _test.go files,
	// without _test and any GOOS/GOARCH suffix.
	testsOf map[string]bool
	// testFiles are the same stems, as spelled.
	testFiles []string
	offers    offers
	// sourceNames are the stems of the directory's non-test .go files, as
	// spelled, without any GOOS/GOARCH suffix.
	sourceNames []string
	// platformBases are the stems a non-test file of the directory adds a
	// GOOS/GOARCH suffix to: reaper for reaper_linux.go.
	platformBases map[string]bool
	// users memoises users.
	usersMemo map[types.Object]map[*file]bool
	// ifaceMemo memoises interfaces.
	ifaceMemo []types.Type
	// build is the name of the directory's Bazel file, and built what it says.
	build, built string
}

// bytesPerLine is the width, in bytes, of the line TinyLines counts: a file
// under TinyLines lines of more than TinyLines lines' bytes holds a long
// literal (a prompt, a template), not a scrap of code.
const bytesPerLine = 64

// minGroup is the fewest methods of one type in one file that are a group:
// moving one of them would split it.
const minGroup = 3

// newPkg reads the pass's files that sit in its directory. A file
// elsewhere, as cgo's output is, is left out.
func newPkg(pass *analysis.Pass, s Settings) *pkg {
	p := &pkg{
		pass: pass, s: s, name: strings.TrimSuffix(pass.Pkg.Name(), "_test"),
		decl: map[string][]*file{}, spec: map[string]*ast.TypeSpec{}, methods: map[string][]method{},
		sources: map[string]bool{}, testsOf: map[string]bool{}, platformBases: map[string]bool{},
	}
	dirs := map[string]int{}
	for _, f := range pass.Files {
		dirs[filepath.Dir(pass.Fset.Position(f.Package).Filename)]++
	}
	dir := ""
	for d, n := range dirs {
		if n > dirs[dir] || n == dirs[dir] && d < dir {
			dir = d
		}
	}
	p.dirName = filepath.Base(dir)
	for _, name := range []string{"BUILD.bazel", "BUILD"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			p.build, p.built = name, string(data)
			break
		}
	}
	for _, f := range pass.Files {
		name := pass.Fset.Position(f.Package).Filename
		if filepath.Dir(name) != dir {
			continue
		}
		tf := pass.Fset.File(f.Package)
		p.files = append(p.files, newFile(f, filepath.Base(name), tf.LineCount(), tf.Size()-tf.Offset(f.Package)))
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			n := e.Name()
			switch {
			case e.IsDir() || !strings.HasSuffix(n, ".go"):
			case strings.HasSuffix(n, "_test.go"):
				stem := dropPlatform(strings.TrimSuffix(n, "_test.go"))
				p.testsOf[norm(stem)] = true
				p.testFiles = append(p.testFiles, stem)
			default:
				base := strings.TrimSuffix(n, ".go")
				stem := dropPlatform(base)
				p.sources[norm(stem)] = true
				p.sourceNames = append(p.sourceNames, stem)
				if stem != base {
					p.platformBases[stem] = true
				}
			}
		}
	}
	for _, f := range p.files {
		for _, d := range f.ast.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					if ts, ok := sp.(*ast.TypeSpec); ok {
						if p.decl[ts.Name.Name] == nil {
							p.types = append(p.types, ts.Name.Name)
							p.spec[ts.Name.Name] = ts
						}
						p.decl[ts.Name.Name] = append(p.decl[ts.Name.Name], f)
					}
				}
			case *ast.FuncDecl:
				if r := recvName(d); r != "" {
					p.methods[r] = append(p.methods[r], method{f, d})
				}
			}
		}
	}
	return p
}

func (p *pkg) run() {
	for _, rule := range []func(){p.receiver, p.testName, p.typeFile, p.fileName, p.grabBag, p.tiny, p.long} {
		rule()
	}
}

// report reports rule's finding at n in f, unless the rule is off or
// exempted there.
func (p *pkg) report(rule string, f *file, n ast.Node, msg string) {
	if !p.s.enabled(rule) || p.s.exempts(rule, p.pass.Pkg.Path(), f.name) {
		return
	}
	pos := f.ast.Package
	if n != nil {
		pos = n.Pos()
	}
	if rule != Receiver {
		msg += p.buildNote(f)
	}
	p.pass.Report(analysis.Diagnostic{Pos: pos, Category: rule, Message: rule + ": " + msg})
}

// buildNote is what to change with f's name, or the files its code goes to,
// where the directory's Bazel file lists f: a target names each file.
func (p *pkg) buildNote(f *file) string {
	if !strings.Contains(p.built, strconv.Quote(f.name)) {
		return ""
	}
	return "; " + p.build + " lists " + f.name + ": update its file lists in the same edit"
}

// typeLines is the lines of typ's non-test, non-generated files: those
// declaring it, and those holding its methods; only its concern files among
// those unless every is set.
func (p *pkg) typeLines(typ string, every bool) int {
	seen := map[*file]bool{}
	n := 0
	add := func(f *file) {
		if !seen[f] && !f.test && !f.generated {
			seen[f] = true
			n += f.lines
		}
	}
	decls := p.decl[typ]
	for _, f := range decls {
		add(f)
	}
	for _, m := range p.methods[typ] {
		if every || m.f.concernOf(typ, decls) {
			add(m.f)
		}
	}
	return n
}

// split reports whether typ's methods may live in <type>_<concern>.go
// files: it is a non-test type whose files pass LongLines.
func (p *pkg) split(typ string) bool {
	decls := p.decl[typ]
	return len(decls) > 0 && !decls[0].test && p.typeLines(typ, false) > p.s.longLines()
}

// concern reports whether f is a concern file the split allows: it holds a
// method of a split type, and is named for that type.
func (p *pkg) concern(f *file) bool {
	for _, typ := range p.types {
		if p.split(typ) && f.concernOf(typ, p.decl[typ]) &&
			slices.ContainsFunc(p.methods[typ], func(m method) bool { return m.f == f }) {
			return true
		}
	}
	return false
}

// receiver reports each method declared in another type's file (one named
// for a type it declares) that nothing ties to the file, but for a method
// in a concern file, in <type>_<concern>.go once its type's files pass
// LongLines, or in a group of minGroup or more in one non-test file, which
// moving one would split; and each method a test file other than
// export_test.go adds to a non-test type. The fix names the one file
// calling the method, else the type's file. Generated files are not read.
func (p *pkg) receiver() {
	for _, typ := range p.types {
		decls := p.decl[typ]
		split, every := p.split(typ), p.typeLines(typ, true)
		home := decls[0].name
		concern := norm(typ) + "_<concern>.go"
		type stray struct {
			method
			owner    string
			testAdds bool
		}
		var strays []stray
		in := map[*file]int{}
		for _, m := range p.methods[typ] {
			if m.f.generated || slices.Contains(decls, m.f) || split && !m.f.test && m.f.concernOf(typ, decls) {
				continue
			}
			testAdds := m.f.test && !decls[0].test && m.f.stem != "export"
			if testAdds && p.needsMethod(typ, m.decl) || !m.f.test && p.onlyUsedIn(m.decl, m.f) {
				continue
			}
			owner := p.anotherTypesFile(m.f, typ, m.decl)
			if testAdds || owner != "" {
				strays = append(strays, stray{m, owner, testAdds})
				in[m.f]++
			}
		}
		for _, st := range strays {
			m, owner, testAdds := st.method, st.owner, st.testAdds
			if !m.f.test && in[m.f] >= minGroup {
				continue
			}
			name := typ + "." + m.decl.Name.Name
			msg := "method " + name + " is outside " + home + ", the file that declares " + typ
			if owner != "" {
				msg += ", in " + m.f.name + ", the file of " + owner + "; neither its name nor its signature names a type or a word of " + m.f.name
			}
			fix := "move it into " + home
			if caller := p.callerFile(m.decl, m.f); caller != nil && caller.name != home && !m.f.test {
				fix = "move it into " + caller.name + ", the one file that calls it"
			}
			switch {
			case testAdds:
				fix = "a test adds a method to " + home + "'s type: make " + m.decl.Name.Name + " a function in the test"
			case m.f.test:
			case split:
				fix += " or a " + concern + " file"
			case every > p.s.longLines():
				fix += ", or rename " + m.f.name + " to " + concern + ": the files of " + typ + " hold " +
					strconv.Itoa(every) + " lines, past " + strconv.Itoa(p.s.longLines())
			default:
				msg += " (its files hold " + strconv.Itoa(every) + " lines, at most " + strconv.Itoa(p.s.longLines()) + ", so no concern files)"
			}
			p.report(Receiver, m.f, m.decl, msg+": "+fix)
		}
	}
}

// anotherTypesFile returns the type whose file f is, when that is not typ
// and method m of typ does not belong in f; "" otherwise. f is U's when it
// declares U, is named for U and not for typ, and U has methods: a type
// with none (a row, a config) is data typ's methods may sit beside. m
// belongs in f when its signature names a type f declares (DB.ListTasks
// returning []Task in tasks.go), its name holds a word of f's name
// (Daemon.verbTMLPatch in tml_surface.go, DeltaSecrets in deltastream.go),
// its body is built on a type of f (see buildsOn), or f is named for m.
func (p *pkg) anotherTypesFile(f *file, typ string, m *ast.FuncDecl) string {
	if f.namedForType(typ, p.name) || f.namedForType(m.Name.Name, p.name) || namesAWordOf(m.Name.Name, f.stem) ||
		compounds(m.Name.Name, f.stem) || p.signatureNamesATypeOf(m, f) || p.buildsOn(m, f, typ) ||
		p.signatureNamesWordOf(m, f) || p.buildsFor(typ, f) {
		return ""
	}
	for _, u := range p.types {
		if u != typ && len(p.methods[u]) > 0 && slices.Contains(p.decl[u], f) && f.namedForType(u, p.name) &&
			!namesWords(m.Name.Name, u) {
			return u
		}
	}
	return ""
}

// signatureNamesWordOf reports whether a type m's signature names, of any
// package but the universe's, holds a word of f's name: Begin(q
// usage.Request) in request.go.
func (p *pkg) signatureNamesWordOf(m *ast.FuncDecl, f *file) bool {
	found := false
	ast.Inspect(m.Type, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !found {
			if tn, ok := p.pass.TypesInfo.Uses[id].(*types.TypeName); ok && tn.Pkg() != nil && namesAWordOf(id.Name, f.stem) {
				found = true
			}
		}
		return !found
	})
	return found
}

// namesAWordOf reports whether name holds a part of a file stem of three or
// more letters as a word, or the stem spells a run of its words:
// verbTMLPatch holds tml of tml_surface, agentMailCopy agent and mail of
// agent_mail_view, and replyfiles spells ReplyFile of attachReplyFile.
func namesAWordOf(name, stem string) bool {
	return slices.ContainsFunc(strings.Split(stem, "_"), func(part string) bool {
		return len(part) >= 3 && namesWords(name, part)
	}) || slices.ContainsFunc(variants(stem), func(v string) bool { return covers(v, name, false) })
}

// buildsOn reports whether m's body calls a method of a type of the package
// that f declares, other than typ: advisoryHandoff.applyAndPush runs
// git.fetch and git.run of advisoryGit, declared in advisory_git.go, which
// is its concern's file.
func (p *pkg) buildsOn(m *ast.FuncDecl, f *file, typ string) bool {
	if m.Body == nil {
		return false
	}
	found := false
	ast.Inspect(m.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || found {
			return !found
		}
		fn, ok := p.pass.TypesInfo.Uses[sel.Sel].(*types.Func)
		if !ok {
			return true
		}
		recv := fn.Type().(*types.Signature).Recv()
		if recv == nil {
			return true
		}
		t := recv.Type()
		if ptr, ok := t.(*types.Pointer); ok {
			t = ptr.Elem()
		}
		if named, ok := t.(*types.Named); ok && named.Obj().Pkg() == p.pass.Pkg && named.Obj().Name() != typ &&
			slices.Contains(p.decl[named.Obj().Name()], f) {
			found = true
		}
		return !found
	})
	return found
}

// buildsFor reports whether f holds a method of typ that calls a function f
// declares: ClawHubConfig.BuildRegistry, which calls NewClawHubRegistry in
// clawhub_registry.go, ties the other methods of its config to that file.
func (p *pkg) buildsFor(typ string, f *file) bool {
	return slices.ContainsFunc(p.methods[typ], func(m method) bool {
		if m.f != f || m.decl.Body == nil {
			return false
		}
		found := false
		ast.Inspect(m.decl.Body, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return !found
			}
			fn, ok := p.pass.TypesInfo.Uses[id].(*types.Func)
			if ok && fn.Signature().Recv() == nil && fn.Pkg() == p.pass.Pkg && p.pass.Fset.Position(fn.Pos()).Filename == p.path(f) {
				found = true
			}
			return !found
		})
		return found
	})
}

// onlyUsedIn reports whether every use of m outside tests is in f, the file
// it is in: it sits with its caller.
func (p *pkg) onlyUsedIn(m *ast.FuncDecl, f *file) bool {
	in := p.users()[p.pass.TypesInfo.Defs[m.Name]]
	return len(in) == 1 && in[f]
}

// needsMethod reports whether m, which a test adds to typ, cannot be a
// function: an interface the package names asks for it and typ meets it
// (var _ hasSynced = &Pod{}), or a test uses it as a value (run(s.env)),
// where a function would need a closure at each use.
func (p *pkg) needsMethod(typ string, m *ast.FuncDecl) bool {
	tn, ok := p.pass.Pkg.Scope().Lookup(typ).(*types.TypeName)
	if !ok {
		return false
	}
	for _, i := range p.interfaces() {
		obj, _, _ := types.LookupFieldOrMethod(i, false, p.pass.Pkg, m.Name.Name)
		if iface := i.Underlying().(*types.Interface); obj != nil && (types.Implements(tn.Type(), iface) || types.Implements(types.NewPointer(tn.Type()), iface)) {
			return true
		}
	}
	obj, called, used := p.pass.TypesInfo.Defs[m.Name], 0, 0
	for _, g := range p.files {
		ast.Inspect(g.ast, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok && p.pass.TypesInfo.Uses[sel.Sel] == obj {
					called++
				}
			case *ast.Ident:
				if p.pass.TypesInfo.Uses[n] == obj {
					used++
				}
			}
			return true
		})
	}
	return used > called
}

// interfaces are the named interfaces the package's code names, its own or
// another package's.
func (p *pkg) interfaces() []types.Type {
	if p.ifaceMemo != nil {
		return p.ifaceMemo
	}
	seen := map[types.Object]bool{}
	p.ifaceMemo = []types.Type{}
	for _, objs := range []map[*ast.Ident]types.Object{p.pass.TypesInfo.Uses, p.pass.TypesInfo.Defs} {
		for _, obj := range objs {
			tn, ok := obj.(*types.TypeName)
			if !ok || seen[tn] || !types.IsInterface(tn.Type()) {
				continue
			}
			seen[tn] = true
			if _, param := tn.Type().(*types.TypeParam); !param {
				p.ifaceMemo = append(p.ifaceMemo, tn.Type())
			}
		}
	}
	return p.ifaceMemo
}

// callerFile is the one non-test file of the package, other
// than f, whose code calls m, when all of m's callers sit in it; nil when
// there is none or more than one.
func (p *pkg) callerFile(m *ast.FuncDecl, f *file) *file {
	obj := p.pass.TypesInfo.Defs[m.Name]
	if obj == nil {
		return nil
	}
	in := p.users()[obj]
	if len(in) != 1 {
		return nil
	}
	for g := range in {
		if g != f {
			return g
		}
	}
	return nil
}

// users maps each object the package's non-test files use to the files
// that use it, built once. A method of a generic type is keyed by its
// origin, the object its declaration defines.
func (p *pkg) users() map[types.Object]map[*file]bool {
	if p.usersMemo != nil {
		return p.usersMemo
	}
	p.usersMemo = map[types.Object]map[*file]bool{}
	for _, g := range p.files {
		if g.test {
			continue
		}
		ast.Inspect(g.ast, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if obj := p.pass.TypesInfo.Uses[id]; obj != nil {
					if fn, ok := obj.(*types.Func); ok {
						obj = fn.Origin()
					}
					if p.usersMemo[obj] == nil {
						p.usersMemo[obj] = map[*file]bool{}
					}
					p.usersMemo[obj][g] = true
				}
			}
			return true
		})
	}
	return p.usersMemo
}

// signatureNamesATypeOf reports whether a parameter or result type of m
// refers to a type of the package that f declares.
func (p *pkg) signatureNamesATypeOf(m *ast.FuncDecl, f *file) bool {
	found := false
	check := func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if tn, ok := p.pass.TypesInfo.Uses[id].(*types.TypeName); ok && tn.Pkg() == p.pass.Pkg &&
				slices.Contains(p.decl[tn.Name()], f) {
				found = true
			}
		}
		return !found
	}
	ast.Inspect(m.Type, check)
	return found
}

// namesASource reports whether a test stem names a source file of the
// directory, alone, with one of testSuffixes, or followed by an aspect:
// root_special_test.go tests one aspect of root.go. An aspect of the file
// named for the package is ownTest's to judge.
func (p *pkg) namesASource(stem string) bool {
	cands := []string{stem}
	for _, suf := range testSuffixes {
		if s, ok := strings.CutSuffix(stem, suf); ok {
			cands = append(cands, s)
		}
	}
	for i := range len(stem) {
		if pre := stem[:i]; stem[i] == '_' && norm(pre) != norm(p.name) && norm(pre) != norm(p.dirName) {
			cands = append(cands, pre)
		}
	}
	return slices.ContainsFunc(cands, func(c string) bool { return p.sources[norm(c)] })
}

// testName reports each _test.go file that names no source file of its
// directory and no declaration of the package it tests. Not reported: the
// package's own test files and testStems, Go's conventions; a directory of
// tests, with no source file or only harnessStems; a test file with no
// test, which holds what the tests share; and a test file that uses no
// declaration of the package's source files (an integration suite, a lint
// of data files), which names its tests for what they exercise.
func (p *pkg) testName() {
	if len(p.sources) == 0 || p.testSuite() {
		return
	}
	var decls []string
	for _, f := range p.files {
		if !f.test || f.exempt() || !f.hasTests() || p.isGrabBag(f.stem) || p.namesASource(f.stem) ||
			slices.Contains(testStems, f.stem) || strings.HasPrefix(f.stem, "example_") || !p.testsSource(f) {
			continue
		}
		if decls == nil {
			decls = p.tested()
		}
		if slices.ContainsFunc(variants(f.stem), func(v string) bool {
			return slices.ContainsFunc(decls, func(n string) bool { return covers(v, n, false) })
		}) {
			continue
		}
		if p.ownTest(f.stem) || f.namedForItsTests() || p.namedByWords(f) {
			continue
		}
		p.report(TestName, f, nil, f.name+" names no source file in its directory: "+p.testHome(f))
	}
}

// testSuite reports whether every non-test file of the package has one of
// harnessStems.
func (p *pkg) testSuite() bool {
	for s := range p.sources {
		if !slices.Contains(harnessStems, s) {
			return false
		}
	}
	return true
}

// ownTest reports whether a test stem is the package's own: the package's
// or directory's name, alone or with one of testSuffixes, a plural's s
// aside (sitematrix_integration_test.go in package sitesmatrix); or the
// package's name, "_", and a source file's stem or, in package main, a
// subcommand's name. A stem naming a declaration is read before this.
func (p *pkg) ownTest(stem string) bool {
	base := stem
	for _, suf := range testSuffixes {
		base = strings.TrimSuffix(base, suf)
	}
	if oneS(norm(base), norm(p.name)) || oneS(norm(base), norm(p.dirName)) {
		return true
	}
	rest, ok := strings.CutPrefix(base, p.name+"_")
	if !ok {
		return false
	}
	return p.namesASource(rest) || p.name == "main" && slices.Contains(p.subcommands(), norm(rest))
}

// oneS reports whether a and b are equal, or one is the other with one s
// added: sitematrix and sitesmatrix.
func oneS(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if a == b {
		return true
	}
	if len(b) != len(a)+1 {
		return false
	}
	for i := range b {
		if b[i] == 's' && b[:i]+b[i+1:] == a {
			return true
		}
	}
	return false
}

// subcommands are the norm'd names of the subcommands a command's non-test
// files declare: a string case of a switch on an argument (os.Args[1],
// args[0], fs.Arg(0)), and the first word of the Name or Use of a composite
// literal of a type named Command (urfave/cli, cobra, ffcli).
func (p *pkg) subcommands() []string {
	var out []string
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok {
			if s, err := strconv.Unquote(lit.Value); err == nil && lit.Kind == token.STRING {
				if word, _, _ := strings.Cut(strings.TrimSpace(s), " "); word != "" {
					out = append(out, norm(word))
				}
			}
		}
	}
	for _, f := range p.files {
		if f.test {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SwitchStmt:
				if !isArg(n.Tag) {
					break
				}
				for _, s := range n.Body.List {
					for _, e := range s.(*ast.CaseClause).List {
						add(e)
					}
				}
			case *ast.CompositeLit:
				if !p.isCommand(n) {
					break
				}
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok && (key.Name == "Name" || key.Name == "Use") {
							add(kv.Value)
						}
					}
				}
			}
			return true
		})
	}
	return out
}

// isArg reports whether e reads a command-line argument: an index of a
// value named Args or args, or a call of a function or method named Arg.
func isArg(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		switch x := e.X.(type) {
		case *ast.Ident:
			return x.Name == "args" || x.Name == "Args"
		case *ast.SelectorExpr:
			return x.Sel.Name == "Args"
		}
	case *ast.CallExpr:
		switch fun := e.Fun.(type) {
		case *ast.Ident:
			return fun.Name == "Arg"
		case *ast.SelectorExpr:
			return fun.Sel.Name == "Arg"
		}
	}
	return false
}

// isCommand reports whether lit is of a struct type named Command, or a
// pointer to one.
func (p *pkg) isCommand(lit *ast.CompositeLit) bool {
	return isCommandType(p.pass.TypesInfo.TypeOf(lit))
}

// isCommandType reports whether t is a type named Command, or a pointer to
// one: cobra's, urfave/cli's and ffcli's command types.
func isCommandType(t types.Type) bool {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Name() == "Command"
}

// declaresCommand reports whether f declares a package-level var of a
// command type, or a function whose one result is one.
func (p *pkg) declaresCommand(f *file) bool {
	for _, d := range f.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			fn, ok := p.pass.TypesInfo.Defs[d.Name].(*types.Func)
			if !ok || d.Recv != nil {
				continue
			}
			if res := fn.Signature().Results(); res.Len() == 1 && isCommandType(res.At(0).Type()) {
				return true
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if ok && slices.ContainsFunc(vs.Names, func(n *ast.Ident) bool {
					obj := p.pass.TypesInfo.Defs[n]
					return obj != nil && isCommandType(obj.Type())
				}) {
					return true
				}
			}
		}
	}
	return false
}

// tested is testedNames, computed once.
func (p *pkg) tested() []string {
	if p.testedMemo == nil {
		p.testedMemo = p.testedNames()
	}
	return p.testedMemo
}

// testedPkg is the package under test: the pass's package, or for an
// external test package, the package it imports under the path without
// _test.
func (p *pkg) testedPkg() *types.Package {
	tested := p.pass.Pkg
	if path, ok := strings.CutSuffix(tested.Path(), "_test"); ok {
		for _, imp := range tested.Imports() {
			if imp.Path() == path {
				tested = imp
			}
		}
	}
	return tested
}

// testsSource reports whether test file f uses a declaration of a non-test
// file of the package under test.
func (p *pkg) testsSource(f *file) bool {
	tested, found := p.testedPkg(), false
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if obj := p.pass.TypesInfo.Uses[id]; obj != nil && obj.Pkg() == tested &&
				!strings.HasSuffix(p.pass.Fset.Position(obj.Pos()).Filename, "_test.go") {
				found = true
			}
		}
		return !found
	})
	return found
}

// testedNames are the package-level names, and the method names, that the
// non-test files of the package under test (testedPkg) declare.
func (p *pkg) testedNames() []string {
	tested := p.testedPkg()
	out := []string{}
	add := func(obj types.Object) {
		if !strings.HasSuffix(p.pass.Fset.Position(obj.Pos()).Filename, "_test.go") {
			out = append(out, obj.Name())
		}
	}
	scope := tested.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		add(obj)
		if named, ok := obj.Type().(*types.Named); ok && obj.Pkg() == tested {
			for m := range named.Methods() {
				add(m)
			}
		}
	}
	return out
}

// typeFile reports each non-test type with methods whose declaring file is
// not named for it.
func (p *pkg) typeFile() {
	for _, typ := range p.types {
		decls := p.decl[typ]
		if len(decls) != 1 || len(p.methods[typ]) == 0 {
			continue
		}
		f := decls[0]
		if f.test || f.exempt() || f.namedForType(typ, p.name) || p.namedForPackage(f) {
			continue
		}
		p.report(TypeFile, f, p.spec[typ], "type "+typ+" has "+strconv.Itoa(len(p.methods[typ]))+
			" method(s) but is declared in "+f.name+": move it and its methods into "+norm(typ)+".go")
	}
}

// namedForPackage reports whether f is named for its package or
// directory, or is main.go of a command: the file a package's own types
// live in.
func (p *pkg) namedForPackage(f *file) bool {
	stem := norm(f.stem)
	return stem == norm(p.name) || stem == norm(p.dirName) || p.name == "main" && stem == "main"
}

// namedFor reports whether f's name, or a trailing run of its parts, spells
// a run of words of something it declares; or is its package's or
// directory's name; or names a type whose concern file it is.
func (p *pkg) namedFor(f *file) bool {
	if p.namedForPackage(f) || norm(f.stem) == "errors" && f.holdsErrors() {
		return true
	}
	for _, n := range f.names() {
		if slices.ContainsFunc(variants(f.stem), func(v string) bool { return covers(v, n, false) }) {
			return true
		}
		if decls := p.decl[n]; len(decls) > 0 && f.concernOf(n, decls) {
			return true
		}
	}
	return false
}

// fileName reports each non-test file named for nothing it declares.
func (p *pkg) fileName() {
	for _, f := range p.files {
		if f.test || f.exempt() || p.isGrabBag(f.stem) || p.namedFor(f) {
			continue
		}
		p.report(FileName, f, nil, f.name+" is named for nothing it declares: rename it for the type it declares, "+
			"or move each declaration to the file of the type it serves"+p.embedNote(f))
	}
}

// domainWords are the grab-bag words that also name a thing: base in
// codemeta_base.go is one of the nine codemeta_*.go products. In a family of
// files of one prefix such a word is read as the member's name.
var domainWords = map[string]bool{"base": true, "manager": true}

// isGrabBag reports whether stem has a grab-bag part that names no type of
// the package's non-test files (types.go holding a type Types is named),
// and is not the package's own name. A stem of two or more parts that spells
// a declaration of the package under test uses the word as a domain term:
// helper_config.go holds HelperConfig.
func (p *pkg) isGrabBag(stem string) bool {
	if norm(stem) == norm(p.name) || norm(stem) == norm(p.dirName) {
		return false
	}
	if strings.Contains(stem, "_") && slices.ContainsFunc(p.tested(), func(n string) bool { return covers(norm(stem), n, false) }) {
		return false
	}
	bag := p.s.grabBag()
	prefix, _, _ := strings.Cut(stem, "_")
	return slices.ContainsFunc(strings.Split(stem, "_"), func(part string) bool {
		if !slices.Contains(bag, part) || domainWords[part] && part != prefix && p.prefixed(prefix) >= minGroup {
			return false
		}
		return !slices.ContainsFunc(p.types, func(typ string) bool {
			return !p.decl[typ][0].test && covers(part, typ, true)
		})
	})
}

// grabBag reports each file, test or not, with a grab-bag name, but for a
// source file's test, a test file of a directory with no source file or
// with no test in it, a <domain>_types.go of types alone, a types.go mostly
// of types, and a <concern>_helpers.go other files share (namedConcern). A
// types file holding more is told to move the rest and keep its types; a
// file told to go is offered a name for its concern.
func (p *pkg) grabBag() {
	for _, f := range p.files {
		if f.exempt() || !p.isGrabBag(f.stem) || f.test && p.domainTest(f) || f.test && (p.sources[norm(f.stem)] || len(p.sources) == 0 || !f.hasTests()) ||
			f.platform() || p.sharedByVariants(f) || p.namedConcern(f) {
			continue
		}
		domain, ok := strings.CutSuffix(f.stem, "_types")
		if f.stem == "types" {
			domain, ok = p.name, true
		}
		if ok && !f.test && f.declaresType() {
			if st := p.strays(f); len(st.names()) > 0 && (f.stem != "types" || len(st.names()) > f.typeCount()) && (len(st.funcs) > 0 || st.groups > 1) {
				p.report(GrabBag, f, nil, f.name+" holds the "+domain+" types, and "+st.String()+
					", which no type of it declares or returns: "+st.fix()+", and keep the types here")
			}
			continue
		}
		fix := ""
		if f.test {
			fix = p.testHome(f)
		} else {
			fix = p.grabBagFix(f)
		}
		p.report(GrabBag, f, nil, f.name+" has a grab-bag name: "+fix+p.embedNote(f))
	}
}

// domainTest reports whether test file f uses the grab-bag word of its name
// as a word of its subject: a test it declares holds the word
// (TestSupportedTypesLockstep in agent_supported_types_test.go), or the word
// is one of domainWords beside another (applications_manager_test.go). A
// test file named util or helpers is a grab bag whatever it holds.
func (p *pkg) domainTest(f *file) bool {
	parts := strings.Split(f.stem, "_")
	return len(parts) > 1 && !slices.ContainsFunc(parts, func(part string) bool {
		if !slices.Contains(p.s.grabBag(), part) || domainWords[part] {
			return false
		}
		return part != "types" && part != "impl" || !slices.ContainsFunc(f.names(), func(n string) bool {
			return slices.ContainsFunc(lowerWords(n), func(w string) bool { return oneS(w, part) })
		})
	})
}

// freeName is the file name that renames f for concern, or "" when the
// rename would break something: a test keeps its _test.go, or go test stops
// running it; a name the directory already has would overwrite that file;
// and one ending in _test, a GOOS or a GOARCH would change which builds
// hold the code.
func (p *pkg) freeName(f *file, concern string) string {
	if len(concern) < 3 || concern == f.stem || strings.HasSuffix(concern, "_test") || dropPlatform(concern) != concern {
		return ""
	}
	name := concern + ".go"
	if f.test {
		name = concern + "_test.go"
	}
	if p.isGrabBag(concern) || !p.free(name) || p.embedded(f.name) || !p.offers.take(f, name) {
		return ""
	}
	return name
}

// free reports whether the directory has no file called name.
func (p *pkg) free(name string) bool {
	if len(p.files) == 0 {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(p.path(p.files[0])), name))
	return errors.Is(err, fs.ErrNotExist)
}

// namedConcern reports whether f, a non-test file, has a part besides its
// grab-bag parts that names its concern (reflect_helpers.go) and two other
// files or more use what it declares: the helpers of one concern that many
// files share, which moving into one of them would hide from the rest.
func (p *pkg) namedConcern(f *file) bool {
	if f.test {
		return false
	}
	bag := p.s.grabBag()
	if !slices.ContainsFunc(strings.Split(f.stem, "_"), func(part string) bool { return !slices.Contains(bag, part) }) {
		return false
	}
	others := map[*file]bool{}
	for _, d := range f.ast.Decls {
		for _, id := range declIdents(d) {
			for g := range p.users()[p.pass.TypesInfo.Defs[id]] {
				if g != f {
					others[g] = true
				}
			}
		}
	}
	return len(others) >= 2
}

// declIdents are the names a top-level declaration defines, methods
// included.
func declIdents(d ast.Decl) []*ast.Ident {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return []*ast.Ident{d.Name}
	case *ast.GenDecl:
		var out []*ast.Ident
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				out = append(out, s.Name)
			case *ast.ValueSpec:
				out = append(out, s.Names...)
			}
		}
		return out
	}
	return nil
}

// strays are the names of what f declares besides its types, their methods
// and the functions, constants and variables of those types (a constructor,
// an enum's values, the constants named for a type, AttentionMail beside
// AttentionItem).
func (p *pkg) strays(f *file) strays {
	ofFile := func(t types.Type) bool {
		for {
			switch x := t.(type) {
			case *types.Pointer:
				t = x.Elem()
			case *types.Slice:
				t = x.Elem()
			case *types.Named:
				return x.Obj().Pkg() == p.pass.Pkg && slices.Contains(p.decl[x.Obj().Name()], f)
			default:
				return false
			}
		}
	}
	named := map[string]bool{}
	for _, typ := range p.types {
		if words := lowerWords(typ); slices.Contains(p.decl[typ], f) && len(words) > 0 && len(words[0]) >= 4 {
			named[words[0]] = true
		}
	}
	ofType := func(name string) bool {
		words := lowerWords(name)
		return len(words) > 0 && named[words[0]]
	}
	var out strays
	for _, d := range f.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil {
				continue
			}
			sig, ok := p.pass.TypesInfo.Defs[d.Name].Type().(*types.Signature)
			if ok && sig.Results().Len() > 0 && ofFile(sig.Results().At(0).Type()) {
				continue
			}
			out.funcs = append(out.funcs, d.Name.Name)
		case *ast.GenDecl:
			if d.Tok != token.CONST && d.Tok != token.VAR {
				continue
			}
			n0 := len(out.values)
			for _, s := range d.Specs {
				for _, n := range s.(*ast.ValueSpec).Names {
					if obj := p.pass.TypesInfo.Defs[n]; n.Name != "_" && (obj == nil || !ofFile(obj.Type())) && (d.Tok != token.CONST || !ofType(n.Name)) {
						out.values = append(out.values, n.Name)
					}
				}
			}
			if len(out.values) > n0 {
				out.groups++
			}
		}
	}
	return out
}

// strays are what a types file declares for no type of its own: functions,
// and constants and variables, in how many declarations.
type strays struct {
	funcs, values []string
	groups        int
}

func (s strays) names() []string { return slices.Concat(s.funcs, s.values) }

// String lists the first six.
func (s strays) String() string {
	const shown = 6
	names := s.names()
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:shown], ", ") + " and " + strconv.Itoa(len(names)-shown) + " more"
}

// fix says where strays go: a function to its callers; a group of constants
// whole, as its members are read together.
func (s strays) fix() string {
	const funcs = "move each function into the one file that calls it, or, where there is none, into a file named for what it does"
	const values = "move each group of constants or variables, whole, into the file of the code it configures"
	switch {
	case len(s.values) == 0:
		return funcs
	case len(s.funcs) == 0:
		return values
	}
	return funcs + ", and " + strings.TrimPrefix(values, "move ")
}

// family reports whether f's stem has a prefix part, family_member.go,
// that two or more other non-test files of the directory share: one
// codemod, shortcut or command per file, as codemod_rename.go,
// codemod_split.go and codemod_merge.go are.
func (p *pkg) family(f *file) bool {
	prefix, _, ok := strings.Cut(f.stem, "_")
	if !ok {
		return false
	}
	return p.prefixed(prefix) >= minGroup
}

// prefixed is how many non-test files of the directory are named stem, "_"
// and something more.
func (p *pkg) prefixed(stem string) int {
	n := 0
	for _, s := range p.sourceNames {
		if strings.HasPrefix(s, stem+"_") {
			n++
		}
	}
	return n
}

// suffixFamily reports whether f's stem ends in two parts that two or more
// other non-test files of the directory share, accent_picker_input.go and
// path_picker_input.go beside theme_picker_input.go: a file per item.
func (p *pkg) suffixFamily(f *file) bool {
	parts := strings.Split(f.stem, "_")
	if len(parts) < 3 {
		return false
	}
	suffix := "_" + strings.Join(parts[len(parts)-2:], "_")
	n := 0
	for _, s := range p.sourceNames {
		if strings.HasSuffix(s, suffix) {
			n++
		}
	}
	return n >= 3
}

// sharedConsts reports whether f declares two or more constants and
// nothing else but imports, and they share a type or a first camelCase
// word: a file of a concern's paths, limits or names.
func (p *pkg) sharedConsts(f *file) bool {
	var names []*ast.Ident
	for _, d := range f.ast.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST && g.Tok != token.IMPORT {
			return false
		}
		for _, s := range g.Specs {
			if vs, ok := s.(*ast.ValueSpec); ok {
				names = append(names, vs.Names...)
			}
		}
	}
	if len(names) < 2 {
		return false
	}
	typeOf := func(id *ast.Ident) types.Type {
		if obj := p.pass.TypesInfo.Defs[id]; obj != nil {
			return types.Default(obj.Type())
		}
		return nil
	}
	first := func(id *ast.Ident) string {
		if w := lowerWords(id.Name); len(w) > 0 {
			return w[0]
		}
		return ""
	}
	t0, w0 := typeOf(names[0]), first(names[0])
	sameType, sameWord := t0 != nil, true
	for _, id := range names[1:] {
		t := typeOf(id)
		sameType = sameType && t != nil && types.Identical(t, t0)
		sameWord = sameWord && first(id) == w0
	}
	return sameType || sameWord
}

// tiny reports each non-test file under TinyLines that declares no type,
// but for a package's only file, a platform file or a platform family's
// base (reaper.go), a file of blank imports or of init alone, a file of
// more than TinyLines lines' bytes (a long prompt), a command's own file,
// a file with its own test, one declaration of a <prefix>_*.go family of
// three or more, an item (see item), and a file of related constants.
func (p *pkg) tiny() {
	code := 0
	for _, f := range p.files {
		if !f.test && !f.exempt() {
			code++
		}
	}
	for _, f := range p.files {
		if code <= 1 || f.test || f.exempt() || f.lines >= p.s.tinyLines() || f.bytes > p.s.tinyLines()*bytesPerLine ||
			f.declaresType() || f.forTests() || f.saysWhyApart() || p.embedded(f.name) || f.declaresMain() || f.forTools() || f.embedsNamesake() || p.concern(f) || f.platform() || p.platformBases[f.base] || f.onlyBlankImports() || f.onlyInit() ||
			p.declaresCommand(f) || p.testsOf[norm(f.stem)] || f.oneDecl() && p.family(f) || p.suffixFamily(f) || p.sharedConsts(f) || p.item(f) || p.methodItem(f) ||
			p.sharedByVariants(f) || p.siblingRegistration(f) {
			continue
		}
		if fix, ok := p.tinyFix(f); ok {
			p.report(Tiny, f, nil, f.name+" is "+strconv.Itoa(f.lines)+" lines and declares no type: "+fix)
		}
	}
}

// siblingRegistration reports whether f is laid out the way its sibling
// packages lay theirs: two other directories beside the package's hold a file
// of the same name that declares a function f does, as each of Hugo's tpl/*
// packages registers its namespace in the init of init.go, and each of a
// CLI's command packages lists its commands in the Shortcuts of
// shortcuts.go. Folding one away breaks the pattern a reader finds the rest
// by.
func (p *pkg) siblingRegistration(f *file) bool {
	var funcs []string
	for _, d := range f.ast.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
			funcs = append(funcs, "\nfunc "+fd.Name.Name+"(")
		}
	}
	dir := filepath.Dir(p.pass.Fset.File(f.ast.Pos()).Name())
	entries, err := os.ReadDir(filepath.Dir(dir))
	if err != nil {
		return false
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() && e.Name() != filepath.Base(dir) {
			src, err := os.ReadFile(filepath.Join(filepath.Dir(dir), e.Name(), f.name))
			if err == nil && slices.ContainsFunc(funcs, func(fn string) bool { return strings.Contains(string(src), fn) }) {
				n++
			}
		}
	}
	return n >= 2
}

// sharedByVariants reports whether a file that builds only on some
// platforms or under a build tag uses a declaration of f: f is what the
// build variants share (progress_shared.go beside progress.go, !wasm, and
// progress_wasm.go), and folding it into a file of one variant breaks the
// others. A file with a GOOS or GOARCH suffix, or a build constraint, is
// itself a variant: its declarations move only among its own variant's
// files.
func (p *pkg) sharedByVariants(f *file) bool {
	users := p.users()
	for _, d := range f.ast.Decls {
		var ids []*ast.Ident
		switch d := d.(type) {
		case *ast.FuncDecl:
			ids = append(ids, d.Name)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.ValueSpec:
					ids = append(ids, s.Names...)
				case *ast.TypeSpec:
					ids = append(ids, s.Name)
				}
			}
		}
		for _, id := range ids {
			for g := range users[p.pass.TypesInfo.Defs[id]] {
				if g != f && g.platform() {
					return true
				}
			}
		}
	}
	return false
}

// item reports whether f is one item of a package kept a file per item: it
// declares an exported function it is named for, and two or more other
// files of the package each declare one of the same signature that they
// are named for, as claude.go, codex.go and t3code.go each hold an app's
// func(home string) string.
func (p *pkg) item(f *file) bool {
	sigs := p.namedFuncs(f)
	if len(sigs) == 0 {
		return false
	}
	n := 0
	for _, g := range p.files {
		if g != f && !g.test && !g.exempt() && slices.ContainsFunc(p.namedFuncs(g), func(t types.Type) bool {
			return slices.ContainsFunc(sigs, func(s types.Type) bool { return types.Identical(s, t) })
		}) {
			n++
		}
	}
	return n >= 2
}

// namedFuncs are the signatures of the exported functions f declares and
// is named for.
func (p *pkg) namedFuncs(f *file) []types.Type {
	var out []types.Type
	for _, d := range f.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !fd.Name.IsExported() ||
			!slices.ContainsFunc(variants(f.stem), func(v string) bool { return covers(v, fd.Name.Name, false) }) {
			continue
		}
		if obj := p.pass.TypesInfo.Defs[fd.Name]; obj != nil {
			out = append(out, obj.Type())
		}
	}
	return out
}

// long reports each non-test file over LongLines.
func (p *pkg) long() {
	for _, f := range p.files {
		if !f.test && !f.exempt() && f.lines > p.s.longLines() {
			p.report(Long, f, nil, f.name+" is "+strconv.Itoa(f.lines)+" lines, over "+strconv.Itoa(p.s.longLines())+
				": split it, a file per type, or a <type>_<concern>.go file per concern of a large type")
		}
	}
}
