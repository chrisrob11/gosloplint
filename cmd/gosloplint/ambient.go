package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/pkgpattern"
)

// The two kinds of ambient read: the wall clock and the global random
// source.
const (
	kindClock  = "clock"
	kindRandom = "random source"
)

// ambient is the ambient findings of units: a call reading the wall clock
// or the global random source, in the non-test files of a non-main
// package that takes that kind elsewhere (or that cfg names, or every
// package with -ambient-all).
func ambient(units []fileUnit, cfg sloppyConfig) []expFinding {
	takes := map[string]map[string]bool{}
	for _, u := range units {
		if u.test {
			continue
		}
		if takes[u.path] == nil {
			takes[u.path] = map[string]bool{}
		}
		for k := range injected(u.pkg.TypesInfo, u.file) {
			takes[u.path][k] = true
		}
	}
	var out []expFinding
	for _, u := range units {
		if u.test || u.pkg.Types.Name() == "main" {
			continue
		}
		all := cfg.ambientAll || pkgpattern.Any(cfg.ambientPkgs, u.path)
		timers := stopwatches(u.pkg.TypesInfo, u.file)
		var stack []ast.Node
		ast.Inspect(u.file, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, _ := calleeOf(u.pkg.TypesInfo, c.Fun)
			kind := ambientKind(fn)
			if kind == "" || !all && !takes[u.path][kind] || timers[c] || clockSource(u.pkg.TypesInfo, stack) || seeds(u.pkg.TypesInfo, stack) {
				return true
			}
			why := fmt.Sprintf("a package that takes a %s elsewhere", kind)
			if all {
				why = "this package"
			}
			msg := fmt.Sprintf("%s.%s reads the ambient %s in %s: take the %s as a parameter or field", fn.Pkg().Name(), fn.Name(), kind, why, kind)
			if f, ok := u.finding(ambientName, c.Pos(), msg); ok {
				out = append(out, f)
			}
			return true
		})
	}
	return out
}

// ambientKind is the kind of ambient read a call of fn is, or "": time.Now,
// Since or Until, or a top-level func of math/rand or math/rand/v2 other
// than a constructor.
func ambientKind(fn *types.Func) string {
	if fn == nil || fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return ""
	}
	switch fn.Pkg().Path() {
	case "time":
		if fn.Name() == "Now" || fn.Name() == "Since" || fn.Name() == "Until" {
			return kindClock
		}
	case "math/rand", "math/rand/v2":
		if !strings.HasPrefix(fn.Name(), "New") {
			return kindRandom
		}
	}
	return ""
}

// clockSource reports whether the innermost func of stack is itself a
// clock: a func() time.Time, a method named Now, or a func literal that
// is a package variable's value. Such a func is what a package injects,
// or its default, and it must read the real clock.
func clockSource(info *types.Info, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		var sig *types.Signature
		switch f := stack[i].(type) {
		case *ast.FuncLit:
			if vs, ok := stack[i-1].(*ast.ValueSpec); ok && packageLevel(info, vs) {
				return true
			}
			sig, _ = info.TypeOf(f).(*types.Signature)
		case *ast.FuncDecl:
			if f.Recv != nil && f.Name.Name == "Now" {
				return true
			}
			if fn, ok := info.Defs[f.Name].(*types.Func); ok {
				sig = fn.Signature()
			}
		default:
			continue
		}
		return sig != nil && clockFunc(sig)
	}
	return false
}

// packageLevel reports whether vs declares package variables.
func packageLevel(info *types.Info, vs *ast.ValueSpec) bool {
	obj := info.Defs[vs.Names[0]]
	return obj != nil && obj.Parent() == obj.Pkg().Scope()
}

// seeds reports whether the call ending stack is an argument of a
// math/rand constructor or Seed: the clock seeds a source there.
func seeds(info *types.Info, stack []ast.Node) bool {
	for i := len(stack) - 2; i >= 0; i-- {
		c, ok := stack[i].(*ast.CallExpr)
		if !ok {
			continue
		}
		fn, _ := calleeOf(info, c.Fun)
		if fn == nil || fn.Pkg() == nil {
			continue
		}
		p := fn.Pkg().Path()
		if (p == "math/rand" || p == "math/rand/v2") && (strings.HasPrefix(fn.Name(), "New") || fn.Name() == "Seed") {
			return true
		}
	}
	return false
}

// stopwatches is the time.Now and time.Since calls of f that time an
// interval: start := time.Now(), with start never assigned again and
// read only by time.Since(start). The interval is measured, not decided
// on, so a test has no clock to pin there.
func stopwatches(info *types.Info, f *ast.File) map[*ast.CallExpr]bool {
	isTime := func(c *ast.CallExpr, name string) bool {
		fn, _ := calleeOf(info, c.Fun)
		return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == name && fn.Signature().Recv() == nil
	}
	starts := map[*types.Var]*ast.CallExpr{}
	since := map[*types.Var][]*ast.CallExpr{}
	other := map[*types.Var]bool{}
	sinceArg := map[*ast.Ident]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE || len(n.Lhs) != len(n.Rhs) {
				return true
			}
			for i, l := range n.Lhs {
				c, ok := ast.Unparen(n.Rhs[i]).(*ast.CallExpr)
				if v, isVar := info.Defs[ident(l)].(*types.Var); isVar && ok && isTime(c, "Now") {
					starts[v] = c
				}
			}
		case *ast.CallExpr:
			if isTime(n, "Since") && len(n.Args) == 1 {
				if id := ident(n.Args[0]); id != nil {
					if v, ok := info.Uses[id].(*types.Var); ok {
						since[v] = append(since[v], n)
						sinceArg[id] = true
					}
				}
			}
		}
		return true
	})
	for id, obj := range info.Uses {
		if v, ok := obj.(*types.Var); ok && starts[v] != nil && !sinceArg[id] && id.Pos() >= f.Pos() && id.End() <= f.End() {
			other[v] = true
		}
	}
	out := map[*ast.CallExpr]bool{}
	for v, start := range starts {
		if other[v] || len(since[v]) == 0 {
			continue
		}
		out[start] = true
		for _, c := range since[v] {
			out[c] = true
		}
	}
	return out
}

// injected is the kinds f takes as a func parameter, a struct field or a
// package variable.
func injected(info *types.Info, f *ast.File) map[string]bool {
	out := map[string]bool{}
	add := func(t types.Type) {
		if k := injectable(t); k != "" {
			out[k] = true
		}
	}
	fields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, fd := range fl.List {
			add(info.TypeOf(fd.Type))
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncType:
			fields(n.Params)
		case *ast.StructType:
			fields(n.Fields)
		case *ast.GenDecl:
			for _, s := range n.Specs {
				if vs, ok := s.(*ast.ValueSpec); ok {
					for _, id := range vs.Names {
						if obj := info.Defs[id]; obj != nil && obj.Parent() == obj.Pkg().Scope() {
							add(obj.Type())
						}
					}
				}
			}
		}
		return true
	})
	return out
}

// injectable is the kind a value of type t supplies, or "": a clock is a
// func() time.Time or a type with a Now() time.Time method; a random
// source is a *rand.Rand or a rand.Source.
func injectable(t types.Type) string {
	if t == nil {
		return ""
	}
	if sig, ok := t.Underlying().(*types.Signature); ok && clockFunc(sig) {
		return kindClock
	}
	if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, "Now"); obj != nil {
		if fn, ok := obj.(*types.Func); ok && clockFunc(fn.Signature()) {
			return kindClock
		}
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil {
		p := n.Obj().Pkg().Path()
		if (p == "math/rand" || p == "math/rand/v2") && (n.Obj().Name() == "Rand" || n.Obj().Name() == "Source") {
			return kindRandom
		}
	}
	return ""
}

// clockFunc reports whether sig is func() time.Time.
func clockFunc(sig *types.Signature) bool {
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	n, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "time" && n.Obj().Name() == "Time"
}
