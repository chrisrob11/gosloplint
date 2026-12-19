package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Carrier is an error that carries a text which no sentinel's message is:
// an error type whose Error method spells it (pflag's ValueRequiredError,
// "flag needs an argument: --%s"), or a sentinel returned with it
// (tagged(ErrInvalidProfileName, "profile name cannot contain '..'"),
// fmt.Errorf("%w: no such table", ErrSchema)). A caller matches the first
// with errors.As and the second with errors.Is.
type Carrier struct {
	// Name is the type's or the sentinel's name.
	Name string
	// Pointer is set for a type whose Error method has a pointer
	// receiver, so errors.As takes a *T.
	Pointer bool
	// Sentinel is set for a sentinel.
	Sentinel bool
	// Text is the folded piece carried.
	Text string
}

// carriers is the carriers files declare: with exported set, only those of
// exported names, which another package can name. Test and generated
// files are not read.
func carriers(fset *token.FileSet, files []*ast.File, info *types.Info, exported bool) []Carrier {
	var out []Carrier
	add := func(c Carrier, s string) {
		for _, p := range pieces(s) {
			if c.Text = p; len(p) >= minText && !slices.Contains(out, c) && (!exported || token.IsExported(c.Name)) {
				out = append(out, c)
			}
		}
	}
	for _, f := range files {
		if ast.IsGenerated(f) || testapi.IsTestFile(fset, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Body != nil && n.Name.Name == "Error" && formatter(n) {
					c, ok := receiverCarrier(n)
					if !ok {
						break
					}
					ast.Inspect(n.Body, func(x ast.Node) bool {
						if lit, ok := x.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							add(c, constant.StringVal(constant.MakeFromLiteral(lit.Value, lit.Kind, 0)))
						}
						return true
					})
				}
			case *ast.CallExpr:
				fn, ok := typeutil.Callee(info, n).(*types.Func)
				if !ok || !returnsAnError(fn.Signature()) {
					break
				}
				name := sentinelArg(info, n)
				if name == "" {
					break
				}
				for _, a := range n.Args {
					if tv := info.Types[a]; tv.Value != nil && tv.Value.Kind() == constant.String {
						add(Carrier{Name: name, Sentinel: true}, constant.StringVal(tv.Value))
					}
				}
			}
			return true
		})
	}
	return out
}

// receiverCarrier is the carrier of the Error method fd, by its receiver's
// type.
func receiverCarrier(fd *ast.FuncDecl) (Carrier, bool) {
	t := fd.Recv.List[0].Type
	star, ptr := t.(*ast.StarExpr)
	if ptr {
		t = star.X
	}
	if ix, ok := t.(*ast.IndexExpr); ok {
		t = ix.X
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return Carrier{}, false
	}
	return Carrier{Name: id.Name, Pointer: ptr}, true
}

// sentinelArg is the name of the one argument of call that is a
// package-level error variable of the package: the sentinel the error it
// builds is returned with. "" when none or several are.
func sentinelArg(info *types.Info, call *ast.CallExpr) string {
	name := ""
	for _, a := range call.Args {
		id := identOf(a)
		v, ok := info.Uses[id].(*types.Var)
		if !ok || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() || !types.Implements(v.Type(), errorType) {
			continue
		}
		if name != "" {
			return ""
		}
		name = v.Name()
	}
	return name
}

// carriedBy is, for text matched in the error src, the one error type or
// sentinel that carries it and how to match it; "" when none or several
// do. The package's own carriers and those of the packages it imports are
// read, the text being whole words of the piece carried, minText or more.
func (e *env) carriedBy(src, text string, qual func(*types.Package) string) string {
	text = fold(text)
	if len(text) < minText {
		return ""
	}
	var found []string
	var match string
	for _, c := range e.carriers {
		if !wordOf(c.Text, text) {
			continue
		}
		name := c.Name
		if c.pkg != nil {
			name = qual(c.pkg) + "." + c.Name
		}
		if slices.Contains(found, name) {
			continue
		}
		found = append(found, name)
		switch {
		case c.Sentinel:
			match = fmt.Sprintf("%s is returned with this text; match it with errors.Is(%s, %s)", name, src, name)
		case c.Pointer:
			match = fmt.Sprintf("%s carries this text; match it with errors.As: var target *%s; errors.As(%s, &target)", name, name, src)
		default:
			match = fmt.Sprintf("%s carries this text; match it with errors.As: var target %s; errors.As(%s, &target)", name, name, src)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return match
}

// importedCarrier is a carrier of a package, nil for the package itself.
type importedCarrier struct {
	pkg *types.Package
	Carrier
}

// markup reports whether text is a single character or markup ("<",
// "</div>"): a test of what an error's text looks like, not of which error
// it is.
func markup(text string) bool {
	t := fold(text)
	if len([]rune(t)) <= 1 || t[0] == '<' {
		return true
	}
	return !slices.ContainsFunc([]byte(t), func(b byte) bool { return b >= 'a' && b <= 'z' })
}
