package ctxthread

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// helperNames are the functions of the package that read one context key,
// and those that set it.
type helperNames struct{ accessors, setters []keyHelper }

// keyHelper is one accessor or setter.
type keyHelper struct {
	name string
	sig  *types.Signature
}

// returning names the first of hs a read of a value of type t can call
// instead: it takes the context and nothing else, and returns a t. It is ""
// when none does, as for one that returns a field of the value.
func returning(hs []keyHelper, t types.Type) string {
	for _, h := range hs {
		if t != nil && h.sig.Params().Len() == 1 && hasType(h.sig.Results(), t) {
			return h.name
		}
	}
	return ""
}

// taking names the first of hs that takes a value of type t to set, or "".
func taking(hs []keyHelper, t types.Type) string {
	for _, h := range hs {
		if t != nil && hasType(h.sig.Params(), t) {
			return h.name
		}
	}
	return ""
}

func hasType(vars *types.Tuple, t types.Type) bool {
	for v := range vars.Variables() {
		if types.Identical(v.Type(), t) {
			return true
		}
	}
	return false
}

// keyHelpers maps each context key, by its declaration and by its named
// type, to the accessors and setters files declare for it.
func keyHelpers(pass *analysis.Pass, files []*ast.File) map[types.Object]*helperNames {
	out := map[types.Object]*helperNames{}
	add := func(key ast.Expr, put func(*helperNames)) {
		ids := []types.Object{keyIdentity(pass, key)}
		if k := classifyKey(pass, key); k.named != nil && k.named != ids[0] {
			ids = append(ids, k.named)
		}
		for _, id := range ids {
			if id == nil {
				continue // a literal key has no declaration to find it by
			}
			if out[id] == nil {
				out[id] = &helperNames{}
			}
			put(out[id])
		}
	}
	for _, f := range files {
		for _, d := range f.Decls {
			decl, ok := d.(*ast.FuncDecl)
			if !ok || decl.Body == nil {
				continue
			}
			h := keyHelper{name: funcLabel(decl), sig: pass.TypesInfo.Defs[decl.Name].(*types.Func).Signature()}
			ast.Inspect(decl.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				switch {
				case !ok:
				case isContextFunc(pass, call, "WithValue") && len(call.Args) == 3:
					if helper(pass, []ast.Node{decl}, pass.TypesInfo.TypeOf(call)) {
						add(call.Args[1], func(o *helperNames) { o.setters = append(o.setters, h) })
					}
				case isContextValue(pass, call) && len(call.Args) == 1:
					if decl.Type.Results != nil && helper(pass, []ast.Node{decl}, nil) {
						add(call.Args[0], func(o *helperNames) { o.accessors = append(o.accessors, h) })
					}
				}
				return true
			})
		}
	}
	return out
}

// funcLabel is decl's name, after its receiver's type for a method.
func funcLabel(decl *ast.FuncDecl) string {
	if decl.Recv == nil {
		return decl.Name.Name
	}
	return "(" + types.ExprString(decl.Recv.List[0].Type) + ")." + decl.Name.Name
}

// helpersOf returns the helpers the package has for key, none of them nil.
func (st *state) helpersOf(pass *analysis.Pass, key ast.Expr) *helperNames {
	if id := keyIdentity(pass, key); id != nil && st.helpers[id] != nil {
		return st.helpers[id]
	}
	return &helperNames{}
}

// tableOnly reports whether the function declaration around call, a
// ctx.Value read, calls nothing else but builtins: it only works on the
// value it reads, as a SetVar that writes one entry of a table the context
// holds does, and so is the accessor for it.
func tableOnly(pass *analysis.Pass, stack []ast.Node, call *ast.CallExpr) bool {
	decl, ok := stack[innermostFunc(stack)].(*ast.FuncDecl)
	if !ok {
		return false
	}
	alone := true
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && c != call && !pass.TypesInfo.Types[c.Fun].IsBuiltin() {
			alone = false
		}
		return alone
	})
	return alone
}
