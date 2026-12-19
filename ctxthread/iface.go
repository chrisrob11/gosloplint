package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// satisfiesInterface reports whether decl is a method that an exported
// interface, of an imported package or of this one, requires of its type
// (driver.Conn's Prepare beside PrepareContext, a Transformer's Transform
// beside TransformWithContext): the method cannot be deleted without
// breaking the interface's users, and the context it makes is the one the
// interface leaves no room to pass.
func satisfiesInterface(pass *analysis.Pass, decl *ast.FuncDecl) bool {
	if decl.Recv == nil {
		return false
	}
	named := receiverNamed(pass, decl)
	if named == nil {
		return false
	}
	pkgs := append(slices.Clone(pass.Pkg.Imports()), pass.Pkg)
	return implementsIn(pkgs, named, func(iface *types.Interface) bool { return hasMethod(iface, decl.Name.Name) }) != nil
}

// implementsForeign reports whether named, or a pointer to it, implements a
// non-empty interface declared in a package this one imports for which
// accept holds.
func implementsForeign(pass *analysis.Pass, named *types.Named, accept func(*types.Interface) bool) bool {
	return implementsIn(pass.Pkg.Imports(), named, accept) != nil
}

// hasMethod reports whether iface has a method called name.
func hasMethod(iface *types.Interface, name string) bool {
	for m := range iface.Methods() {
		if m.Name() == name {
			return true
		}
	}
	return false
}

// implementsIn returns a non-empty exported interface, declared in one of
// pkgs, that named or a pointer to it implements and for which accept
// holds, or nil.
func implementsIn(pkgs []*types.Package, named *types.Named, accept func(*types.Interface) bool) *types.TypeName {
	ptr := types.NewPointer(named)
	for _, imp := range pkgs {
		if imp.Path() == "context" {
			// A struct embedding a Context implements it; that is
			// storing one, not an interface that leaves no room.
			continue
		}
		scope := imp.Scope()
		for _, n := range scope.Names() {
			tn, ok := scope.Lookup(n).(*types.TypeName)
			if !ok || !tn.Exported() || tn.IsAlias() {
				continue
			}
			nt, ok := tn.Type().(*types.Named)
			if !ok || nt.TypeParams().Len() > 0 {
				continue
			}
			iface, ok := nt.Underlying().(*types.Interface)
			if !ok || !iface.IsMethodSet() || iface.NumMethods() == 0 || !accept(iface) {
				continue
			}
			if types.Implements(named, iface) || types.Implements(ptr, iface) {
				return tn
			}
		}
	}
	return nil
}

// noRoomForContext returns whether an interface has a method in uses (the
// methods that read the stored context) and none of its methods can be
// handed a context, as a parameter implementing context.Context (a
// caddy.Context too) or through an *http.Request: a type implementing it
// (an io.Writer) must hold the context it works under.
func noRoomForContext(ctxType types.Type, uses map[string]bool) func(*types.Interface) bool {
	return func(iface *types.Interface) bool {
		needs := false
		for m := range iface.Methods() {
			needs = needs || uses[m.Name()]
			for p := range m.Signature().Params().Variables() {
				if implements(p.Type(), ctxType) || isRequest(p.Type()) {
					return false
				}
			}
		}
		return needs
	}
}

// readersOf returns the names of the methods in decls that read one of
// fields, directly or through another method of the same receiver.
func readersOf(pass *analysis.Pass, decls []*ast.FuncDecl, fields map[types.Object]bool) map[string]bool {
	reads := map[string]bool{}
	calls := map[string][]string{}
	for _, fd := range decls {
		if fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if s := pass.TypesInfo.Selections[sel]; s != nil {
				switch s.Kind() {
				case types.FieldVal:
					reads[fd.Name.Name] = reads[fd.Name.Name] || fields[s.Obj()]
				case types.MethodVal:
					calls[fd.Name.Name] = append(calls[fd.Name.Name], sel.Sel.Name)
				}
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for m, callees := range calls {
			if !reads[m] && slices.ContainsFunc(callees, func(c string) bool { return reads[c] }) {
				reads[m], changed = true, true
			}
		}
	}
	return reads
}
