package ctxthread

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// checkStruct reports each context.Context field of st, whose declared
// name is name (nil for an unnamed struct), unless st holds a cancel func
// too, so it owns the context's lifetime, or is in sent, the types sent on
// a channel: a work item carries its context with it, as http.Request does.
func checkStruct(pass *analysis.Pass, st *ast.StructType, name *types.TypeName, sent map[*types.TypeName]bool) {
	if (name != nil && sent[name]) || holdsCancel(pass, st) {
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
