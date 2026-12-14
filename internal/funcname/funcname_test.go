package funcname_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/chrisrob11/gosloplint/internal/funcname"
)

const src = `package p

type T struct{}

func (T) Val()  {}
func (*T) Ptr() {}

type G[X any] struct{}

func (G[X]) M() {}

type A = T

func F() {}

func use() {
	var g G[int]
	g.M()
	var e error
	_ = e.Error
	var i interface{ Do() }
	i.Do()
	var a A
	a.Val()
}
`

func TestKeyAndShort(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("example.com/p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	scope := pkg.Scope()
	tt := scope.Lookup("T").Type()
	for _, tc := range []struct {
		fn         *types.Func
		key, short string
	}{
		{scope.Lookup("F").(*types.Func), "example.com/p.F", "p.F"},
		{method(tt, "Val"), "example.com/p.T.Val", "p.T.Val"},
		{method(types.NewPointer(tt), "Ptr"), "example.com/p.T.Ptr", "p.T.Ptr"},
	} {
		if got := funcname.Key(tc.fn); got != tc.key {
			t.Errorf("Key(%v) = %q, want %q", tc.fn, got, tc.key)
		}
		if got := funcname.Short(tc.fn); got != tc.short {
			t.Errorf("Short(%v) = %q, want %q", tc.fn, got, tc.short)
		}
	}
	uses := map[string]*types.Func{}
	for id, obj := range info.Uses {
		if fn, ok := obj.(*types.Func); ok {
			uses[id.Name] = fn
		}
	}
	if got := funcname.Key(uses["M"]); got != "example.com/p.G.M" {
		t.Errorf("an instantiated generic's method: Key = %q, want example.com/p.G.M", got)
	}
	if got := funcname.Key(uses["Error"]); got != "" {
		t.Errorf("error.Error: Key = %q, want \"\"", got)
	}
	if got := funcname.Short(uses["Error"]); got != "error.Error" {
		t.Errorf("error.Error: Short = %q, want error.Error", got)
	}
	if got := funcname.Key(uses["Do"]); got != "" {
		t.Errorf("an unnamed interface's method: Key = %q, want \"\"", got)
	}
	if got := funcname.Short(uses["Do"]); got != "p.Do" {
		t.Errorf("an unnamed interface's method: Short = %q, want p.Do", got)
	}
}

func method(t types.Type, name string) *types.Func {
	obj, _, _ := types.LookupFieldOrMethod(t, true, nil, name)
	return obj.(*types.Func)
}
