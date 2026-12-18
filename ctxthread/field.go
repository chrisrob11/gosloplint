package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// checkStruct reports each context.Context field of st, whose declared
// name is name (nil for an unnamed struct), unless st holds a cancel func
// too, so it owns the context's lifetime, or is in sent, the types sent on
// a channel: a work item carries its context with it, as http.Request does.
// A named struct whose context is its product, a fluent builder, or one
// implementing an interface with no room for a context is not reported
// either (see storesByDesign).
func checkStruct(pass *analysis.Pass, st *ast.StructType, name *types.TypeName, sent map[*types.TypeName]bool, methods map[*types.TypeName][]*ast.FuncDecl) {
	if (name != nil && sent[name]) || holdsCancel(pass, st) {
		return
	}
	if name != nil && storesByDesign(pass, st, name, methods[name]) {
		return
	}
	const msg = "context.Context stored in a struct: pass ctx as the first parameter of each method that needs it instead, as the context package asks"
	for _, field := range st.Fields.List {
		if !isContextType(pass.TypesInfo.TypeOf(field.Type)) {
			continue
		}
		if len(field.Names) == 0 {
			report(pass, field, StructField, msg)
		}
		for _, id := range field.Names {
			report(pass, id, StructField, msg)
		}
	}
}

// storesByDesign reports whether the type named name must hold its
// context: a method returns a context.Context (a lease or session whose
// context is what it gives, cancelled when it is lost); a method returns
// its own receiver (a fluent builder, Txn(ctx).If().Then().Commit(), which
// captures the context once as http.NewRequestWithContext does); or the
// type implements an imported interface none of whose methods can take a
// context (an io.Writer), and one of them reads the stored context.
func storesByDesign(pass *analysis.Pass, st *ast.StructType, name *types.TypeName, decls []*ast.FuncDecl) bool {
	named, ok := name.Type().(*types.Named)
	if !ok {
		return false
	}
	fields := map[types.Object]bool{}
	var ctxType types.Type
	for _, f := range st.Fields.List {
		if t := pass.TypesInfo.TypeOf(f.Type); isContextType(t) {
			ctxType = t
			for _, id := range f.Names {
				fields[pass.TypesInfo.Defs[id]] = true
			}
		}
	}
	if ctxType == nil {
		return false
	}
	for m := range named.Methods() {
		res := m.Signature().Results()
		if res.Len() == 1 && isContextType(res.At(0).Type()) {
			return true
		}
	}
	if slices.ContainsFunc(decls, returnsReceiver) {
		return true
	}
	return implementsForeign(pass, named, noRoomForContext(ctxType, readersOf(pass, decls, fields)))
}

// returnsReceiver reports whether a method returns its own receiver.
func returnsReceiver(fd *ast.FuncDecl) bool {
	if fd.Body == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
		return false
	}
	recv := fd.Recv.List[0].Names[0].Name
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) == 1 {
				if id, ok := x.Results[0].(*ast.Ident); ok && id.Name == recv {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// holdsCancel reports whether st has a field of type context.CancelFunc or
// context.CancelCauseFunc, or a func field named for cancelling.
func holdsCancel(pass *analysis.Pass, st *ast.StructType) bool {
	for _, field := range st.Fields.List {
		t := pass.TypesInfo.TypeOf(field.Type)
		if namedIn(t, "context", "CancelFunc") || namedIn(t, "context", "CancelCauseFunc") {
			return true
		}
		if _, ok := t.Underlying().(*types.Signature); !ok {
			continue
		}
		for _, id := range field.Names {
			if strings.Contains(strings.ToLower(id.Name), "cancel") {
				return true
			}
		}
	}
	return false
}

// structNames maps each struct type declared by name in files to its name.
func structNames(pass *analysis.Pass, files []*ast.File) map[*ast.StructType]*types.TypeName {
	out := map[*ast.StructType]*types.TypeName{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok {
				st, isStruct := ts.Type.(*ast.StructType)
				tn, isName := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if isStruct && isName {
					out[st] = tn
				}
			}
			return true
		})
	}
	return out
}

// sentOnChannels returns the named types the package uses as a channel's
// element, directly or through a pointer.
func sentOnChannels(pass *analysis.Pass) map[*types.TypeName]bool {
	out := map[*types.TypeName]bool{}
	for _, tv := range pass.TypesInfo.Types {
		if tv.Type == nil {
			continue
		}
		ch, ok := tv.Type.Underlying().(*types.Chan)
		if !ok {
			continue
		}
		elem := types.Unalias(ch.Elem())
		if p, ok := elem.(*types.Pointer); ok {
			elem = types.Unalias(p.Elem())
		}
		if n, ok := elem.(*types.Named); ok {
			out[n.Origin().Obj()] = true
		}
	}
	return out
}
