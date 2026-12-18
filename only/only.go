// Package only defines an Analyzer that enforces containment declared in the
// code, next to the symbol it restricts, rather than in linter configuration.
//
// Two directives, each a line of a declaration's doc comment, take
// module-relative directory globs (whole path segments; * for one segment,
// a final /... for a subtree; see internal/dirglob):
//
//	//gosloplint:only internal/store/... cmd/migrate
//	func ClearRange(...)
//
//	//gosloplint:confine internal/store/...
//	type RootHandle struct{ ... }
//
// //gosloplint:only goes on a func, method, type, var or const declaration,
// or on a method of an interface type. Reported: each reference to the
// symbol from a package whose directory matches none of the globs. A
// reference is any use the type checker resolves to the symbol, so a method
// called through an interface value, promoted through an embedded field, or
// taken as a method value is caught under any import name.
//
// //gosloplint:confine goes on a type. Reported: the type named in a
// declaration's signature (a func or method's receiver, parameters or
// results, a struct field or interface method of a type declaration, or an
// alias) in a package whose directory matches none of the globs. A local
// variable of the type is not reported: confine keeps the type out of APIs,
// not out of code.
//
// Not reported:
//   - anything in the declaring package's own directory, its test files and
//     external test package included: the declaring package is always
//     allowed;
//   - a forward: inside a method with the restricted method's name and an
//     identical signature (so it implements it), a call of the restricted
//     method on the receiver or on a field or embedded field of it. A
//     decorator has to forward. The wrapper's method takes on the
//     restriction instead (its fact is exported too), so its callers in
//     other packages are judged by the same globs. Anything else inside the
//     wrapper is still reported;
//   - a call reaching the symbol only through an interface or method that is
//     not itself annotated: the directive restricts the symbol it is on;
//   - a package outside the declaring package's module, which is always
//     outside every glob, and so is reported.
//
// A directive with no globs, a malformed glob, confine on something other
// than a type, or either directive on no declaration it can restrict is
// reported where it is written, since a directive that silently does
// nothing is worse than none.
//
// Test files are checked like any other file.
package only

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/dirglob"
	"github.com/chrisrob11/gosloplint/internal/funcname"
	"github.com/chrisrob11/gosloplint/internal/modrel"
)

// Analyzer reports references to a symbol from outside the directories its
// //gosloplint:only directive names, and a type confined by
// //gosloplint:confine in a signature outside its directories.
var Analyzer = &analysis.Analyzer{
	Name:      "only",
	Doc:       "only: report a reference to a symbol from outside the directories its //gosloplint:only directive allows\n\nA //gosloplint:only <dir-glob>... line in a func, method, type, var, const or interface method's doc comment restricts who may reference it; //gosloplint:confine <dir-glob>... on a type restricts where it may appear in a declaration's signature. Globs are module-relative directories of whole segments, with /... for a subtree. The declaring package is always allowed.",
	URL:       "https://github.com/chrisrob11/gosloplint#only",
	Run:       run,
	FactTypes: []analysis.Fact{new(Restriction)},
}

const (
	onlyDirective    = "//gosloplint:only"
	confineDirective = "//gosloplint:confine"
)

// Restriction is the fact exported for each annotated object: where it was
// declared and the globs its directives name.
type Restriction struct {
	Module  string   // the declaring package's module path, "" when unknown
	Dir     string   // the declaring package's directory, relative to Module
	Only    []string // the //gosloplint:only globs
	Confine []string // the //gosloplint:confine globs
}

// AFact marks Restriction as an analysis fact.
func (*Restriction) AFact() {}

func (r *Restriction) String() string {
	var parts []string
	if len(r.Only) > 0 {
		parts = append(parts, "only "+strings.Join(r.Only, " "))
	}
	if len(r.Confine) > 0 {
		parts = append(parts, "confine "+strings.Join(r.Confine, " "))
	}
	return strings.Join(parts, "; ")
}

// allows reports whether the package at pkgPath may use what r restricts
// with globs.
func (r *Restriction) allows(globs []string, pkgPath string) bool {
	dir, ok := modrel.Dir(r.Module, pkgPath)
	return ok && (dir == r.Dir || dirglob.Any(globs, dir))
}

// directive is one //gosloplint:only or :confine line.
type directive struct {
	c     *ast.Comment
	kind  string // onlyDirective or confineDirective
	globs []string
}

func run(pass *analysis.Pass) (any, error) {
	module := modrel.ModulePath(pass)
	pkgPath := modrel.PkgPath(pass)
	dir, _ := modrel.Dir(module, pkgPath)
	for _, f := range pass.Files {
		exportFacts(pass, f, &Restriction{Module: module, Dir: dir})
	}
	for _, f := range pass.Files {
		checkUses(pass, f, pkgPath)
		checkSignatures(pass, f, pkgPath)
	}
	return nil, nil
}

// parse returns the directive c holds, if it is one, reporting a malformed
// one.
func parse(pass *analysis.Pass, c *ast.Comment) (directive, bool) {
	var kind string
	for _, k := range []string{onlyDirective, confineDirective} {
		if c.Text == k || strings.HasPrefix(c.Text, k+" ") || strings.HasPrefix(c.Text, k+"\t") {
			kind = k
		}
	}
	if kind == "" {
		return directive{}, false
	}
	d := directive{c: c, kind: kind, globs: strings.Fields(c.Text[len(kind):])}
	if len(d.globs) == 0 {
		pass.Reportf(c.Pos(), "%s names no directories: write %s <dir-glob> [<dir-glob>...]", kind, kind)
		return directive{}, false
	}
	for _, g := range d.globs {
		if err := dirglob.Valid(g); err != nil {
			pass.Reportf(c.Pos(), "%s: %v", kind, err)
			return directive{}, false
		}
	}
	return d, true
}

// exportFacts exports a Restriction for each object of f a directive
// annotates, reporting each directive that annotates nothing it can.
func exportFacts(pass *analysis.Pass, f *ast.File, base *Restriction) {
	placed := map[*ast.Comment]bool{}
	annotate := func(doc *ast.CommentGroup, ident *ast.Ident, isType bool) {
		if doc == nil || ident == nil {
			return
		}
		obj := pass.TypesInfo.Defs[ident]
		if obj == nil {
			return
		}
		r := *base
		for _, c := range doc.List {
			placed[c] = true
			d, ok := parse(pass, c)
			if !ok {
				continue
			}
			switch {
			case d.kind == onlyDirective:
				r.Only = append(r.Only, d.globs...)
			case isType:
				r.Confine = append(r.Confine, d.globs...)
			default:
				pass.Reportf(c.Pos(), "%s goes on a type declaration; %s is not one", confineDirective, ident.Name)
			}
		}
		if len(r.Only) > 0 || len(r.Confine) > 0 {
			pass.ExportObjectFact(obj, &r)
		}
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			annotate(d.Doc, d.Name, false)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				doc := specDoc(d, spec)
				switch s := spec.(type) {
				case *ast.TypeSpec:
					annotate(doc, s.Name, true)
					annotateInterface(s, annotate)
				case *ast.ValueSpec:
					if len(s.Names) == 1 {
						annotate(doc, s.Names[0], false)
					}
				}
			}
		}
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if placed[c] {
				continue
			}
			if d, ok := parse(pass, c); ok {
				pass.Reportf(c.Pos(), "%s is not in the doc comment of a declaration it can restrict, so it restricts nothing: put it on a func, method, type, var, const or interface method, alone in its declaration", d.kind)
			}
		}
	}
}

// specDoc is spec's doc comment, or its declaration's when the declaration
// holds spec alone.
func specDoc(d *ast.GenDecl, spec ast.Spec) *ast.CommentGroup {
	var doc *ast.CommentGroup
	switch s := spec.(type) {
	case *ast.TypeSpec:
		doc = s.Doc
	case *ast.ValueSpec:
		doc = s.Doc
	}
	if doc == nil && len(d.Specs) == 1 {
		doc = d.Doc
	}
	return doc
}

// annotateInterface annotates the methods of an interface type declared by
// s.
func annotateInterface(s *ast.TypeSpec, annotate func(*ast.CommentGroup, *ast.Ident, bool)) {
	it, ok := s.Type.(*ast.InterfaceType)
	if !ok {
		return
	}
	for _, m := range it.Methods.List {
		if _, isFunc := m.Type.(*ast.FuncType); isFunc && len(m.Names) == 1 {
			annotate(m.Doc, m.Names[0], false)
		}
	}
}

// checkUses reports each reference in f to an object restricted by
// //gosloplint:only that pkgPath may not use.
func checkUses(pass *analysis.Pass, f *ast.File, pkgPath string) {
	for _, decl := range f.Decls {
		w := forwarder(pass, decl)
		ast.Inspect(decl, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			obj := origin(pass.TypesInfo.Uses[id])
			if obj == nil || obj.Pkg() == nil || obj.Pkg() == pass.Pkg {
				return true
			}
			var r Restriction
			if !pass.ImportObjectFact(obj, &r) || len(r.Only) == 0 || r.allows(r.Only, pkgPath) {
				return true
			}
			if w.forwards(id, obj) {
				// The wrapper implements the method it forwards to, so it
				// takes on the restriction and its callers are judged.
				var own Restriction
				if !pass.ImportObjectFact(w.fn, &own) {
					pass.ExportObjectFact(w.fn, &Restriction{Module: r.Module, Dir: r.Dir, Only: r.Only})
				}
				return true
			}
			pass.Reportf(id.Pos(), "%s may be referenced only from %s (//gosloplint:only), not from %s: call what those packages export instead, or move this code into one of them",
				name(obj), strings.Join(r.Only, ", "), pkgPath)
			return true
		})
	}
}

// wrapper is a method declaration and the selector names in its body that
// call a method of the same name on its receiver or a field of it.
type wrapper struct {
	fn    *types.Func
	calls map[*ast.Ident]bool
}

// forwarder returns decl as a wrapper, or nil when it is not a method with
// a named receiver.
func forwarder(pass *analysis.Pass, decl ast.Decl) *wrapper {
	fd, ok := decl.(*ast.FuncDecl)
	if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Body == nil {
		return nil
	}
	recv, _ := pass.TypesInfo.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
	fn, _ := pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if recv == nil || fn == nil {
		return nil
	}
	w := &wrapper{fn: fn, calls: map[*ast.Ident]bool{}}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == fd.Name.Name && fromReceiver(pass, sel.X, recv) {
			w.calls[sel.Sel] = true
		}
		return true
	})
	return w
}

// fromReceiver reports whether e is recv, or a chain of field selections
// rooted at it (c.Txn, c.inner.w).
func fromReceiver(pass *analysis.Pass, e ast.Expr, recv *types.Var) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return pass.TypesInfo.Uses[x] == recv
	case *ast.SelectorExpr:
		s := pass.TypesInfo.Selections[x]
		return s != nil && s.Kind() == types.FieldVal && fromReceiver(pass, x.X, recv)
	}
	return false
}

// forwards reports whether id, a reference to the restricted method m, is
// w forwarding to the method it implements: w has m's name and signature,
// and calls m on its receiver or a field of it.
func (w *wrapper) forwards(id *ast.Ident, m types.Object) bool {
	if w == nil || !w.calls[id] || !isMethod(m) || w.fn.Name() != m.Name() {
		return false
	}
	return types.Identical(w.fn.Signature(), m.(*types.Func).Signature())
}

// checkSignatures reports each confined type named in a declaration's
// signature in f that pkgPath may not declare.
func checkSignatures(pass *analysis.Pass, f *ast.File, pkgPath string) {
	check := func(where string, exprs ...ast.Node) {
		for _, e := range exprs {
			if e == nil || isNilNode(e) {
				continue
			}
			ast.Inspect(e, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				tn, ok := pass.TypesInfo.Uses[id].(*types.TypeName)
				if !ok || tn.Pkg() == nil || tn.Pkg() == pass.Pkg {
					return true
				}
				var r Restriction
				if !pass.ImportObjectFact(tn, &r) || len(r.Confine) == 0 || r.allows(r.Confine, pkgPath) {
					return true
				}
				pass.Reportf(id.Pos(), "%s.%s may appear in a signature only in %s (//gosloplint:confine), not in %s's: take what it gives instead",
					tn.Pkg().Name(), tn.Name(), strings.Join(r.Confine, ", "), where)
				return true
			})
		}
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			check(d.Name.Name, d.Recv, d.Type.Params, d.Type.Results)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if s, ok := spec.(*ast.TypeSpec); ok {
					check(s.Name.Name, s.Type)
				}
			}
		}
	}
}

// isNilNode reports whether n is a typed nil, as an absent *ast.FieldList.
func isNilNode(n ast.Node) bool {
	fl, ok := n.(*ast.FieldList)
	return ok && fl == nil
}

// origin is the generic declaration an instantiated object comes from.
func origin(obj types.Object) types.Object {
	switch o := obj.(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o.Origin()
	}
	return obj
}

func isMethod(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	return ok && fn.Signature().Recv() != nil
}

// name renders obj as a finding names it.
func name(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return funcname.Short(fn)
	}
	return obj.Pkg().Name() + "." + obj.Name()
}
