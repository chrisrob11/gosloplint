package ctxthread

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// checkStruct reports each named context.Context field of typ, of the
// exported type name, that made says the package fills with a context made
// from nothing: its methods run under a context no caller can cancel.
// Options, a struct holding its cancel func or sent on a channel (sent),
// one embedding a Context (a context type of its own, as caddy.Context
// is), and one that stores by design (see storesByDesign) are skipped.
// Each field reported is added to st.fieldReported.
func checkStruct(pass *analysis.Pass, typ *ast.StructType, name *types.TypeName, sent map[*types.TypeName]bool, made map[*types.Var]string, st *state) {
	if name == nil || !name.Exported() || optionsName(name.Name()) || sent[name] || holdsCancel(pass, typ) {
		return
	}
	if storesByDesign(pass, typ, name, st.methods[name]) {
		return
	}
	for _, field := range typ.Fields.List {
		if !isContextType(pass.TypesInfo.TypeOf(field.Type)) {
			continue
		}
		if len(field.Names) == 0 {
			return
		}
		for _, id := range field.Names {
			v, _ := pass.TypesInfo.Defs[id].(*types.Var)
			root := made[v]
			if root == "" {
				continue
			}
			st.fieldReported[v] = true
			msg := name.Name() + " keeps " + root + " in its field " + id.Name +
				", so its methods run under a context no caller can cancel or bound: take ctx as the first parameter of each method that needs it and delete the field"
			if own := st.ownContext(pass, name); len(own) > 0 {
				msg += ". A cancel would not reach " + listed(own) + ", called here without ctx: each such function makes its own context, so pass ctx on to it too"
			}
			msg += ". A call can now end early, so before a method returns because ctx ended, have it undo what it already did that others wait on (a lock, a key, a claim), under a context that has not ended"
			if goHas(pass, id.Pos(), "go1.21") {
				msg += ", context.WithoutCancel(ctx) under a context.WithTimeout"
			}
			if importable(pass) {
				msg += ". Other modules can import this package: if code outside this one calls an exported function you change, keep its signature, " +
					"add a variant that takes ctx, have the old method call it with context.Background(), and mark the old one Deprecated:"
			}
			report(pass, id, StructField, msg)
		}
	}
}

// ownContext names the package's functions that a method of name calls and
// that run under a context they make from nothing, having no parameter for
// one: the wait a cancel of the method's ctx would not end. From etcd's
// recipes, whose Dequeue waits in WaitPrefixEvents.
func (st *state) ownContext(pass *analysis.Pass, name *types.TypeName) []string {
	var out []string
	for _, method := range st.methods[name] {
		if method.Body == nil {
			continue
		}
		for n := range ast.Preorder(method.Body) {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				continue
			}
			fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
			if !ok || slices.Contains(out, fn.Name()) || takesContext(fn) {
				continue
			}
			if decl := st.funcs[fn.Origin()]; decl != nil && decl.Body != nil && makesContext(pass, decl.Body) {
				out = append(out, fn.Name())
			}
		}
	}
	return out
}

func takesContext(fn *types.Func) bool {
	for p := range fn.Signature().Params().Variables() {
		if isContextType(p.Type()) {
			return true
		}
	}
	return false
}

// makesContext reports whether body calls context.Background or
// context.TODO.
func makesContext(pass *analysis.Pass, body *ast.BlockStmt) bool {
	for n := range ast.Preorder(body) {
		if call, ok := n.(*ast.CallExpr); ok && isContextFunc(pass, call, "Background", "TODO") {
			return true
		}
	}
	return false
}

// madeFromNothing maps each struct field the package fills with a context
// made from nothing, in a struct literal or an assignment, to what made
// it: context.Background or context.TODO, directly or through context's
// With functions, or a package-level variable holding one.
func madeFromNothing(pass *analysis.Pass, files []*ast.File, standins map[*types.Var]bool) map[*types.Var]string {
	out := map[*types.Var]string{}
	root := func(e ast.Expr) string {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok && standins[v] {
				return id.Name + ", a context made at import,"
			}
		}
		return rootOf(pass, e)
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CompositeLit:
				st, ok := types.Unalias(pass.TypesInfo.TypeOf(x)).Underlying().(*types.Struct)
				if !ok {
					return true
				}
				for i, e := range x.Elts {
					field, value := fieldOf(pass, st, i, e)
					if r := root(value); field != nil && r != "" {
						out[field] = r
					}
				}
			case *ast.AssignStmt:
				if len(x.Lhs) != len(x.Rhs) {
					return true
				}
				for i, l := range x.Lhs {
					sel, ok := l.(*ast.SelectorExpr)
					if !ok || pass.TypesInfo.Selections[sel] == nil {
						continue
					}
					if v, ok := pass.TypesInfo.Selections[sel].Obj().(*types.Var); ok && v.IsField() {
						if r := root(x.Rhs[i]); r != "" {
							out[v] = r
						}
					}
				}
			}
			return true
		})
	}
	return out
}

// fieldOf returns the field of st the i-th element e of a struct literal
// sets, and the value it sets it to.
func fieldOf(pass *analysis.Pass, st *types.Struct, i int, e ast.Expr) (*types.Var, ast.Expr) {
	if kv, ok := e.(*ast.KeyValueExpr); ok {
		id, _ := kv.Key.(*ast.Ident)
		v, _ := pass.TypesInfo.Uses[id].(*types.Var)
		return v, kv.Value
	}
	if i < st.NumFields() {
		return st.Field(i), e
	}
	return nil, e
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
