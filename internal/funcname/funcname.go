// Package funcname names a function or method the way analyzer flags spell
// one: pkg/path.Func, or pkg/path.Type.Method with the receiver's pointer and
// a generic type's arguments dropped.
package funcname

import "go/types"

// Key returns fn's name as pkg/path.Func or pkg/path.Type.Method, or "" for
// a method of an unnamed type or of no package, such as error.Error.
func Key(fn *types.Func) string {
	fn = fn.Origin()
	if fn.Pkg() == nil {
		return ""
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		return fn.Pkg().Path() + "." + fn.Name()
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	obj := named.Origin().Obj()
	return obj.Pkg().Path() + "." + obj.Name() + "." + fn.Name()
}

// Short returns fn's name as its package name, then Func or Type.Method:
// the form a finding names it by.
func Short(fn *types.Func) string {
	fn = fn.Origin()
	name := Local(fn)
	if fn.Pkg() == nil {
		return name
	}
	return fn.Pkg().Name() + "." + name
}

// Local returns fn's name within its package: Func, or Type.Method with
// the receiver's pointer dropped, or Method alone for a method of an
// unnamed type.
func Local(fn *types.Func) string {
	name := fn.Name()
	if recv := fn.Signature().Recv(); recv != nil {
		t := types.Unalias(recv.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if named, ok := t.(*types.Named); ok {
			name = named.Obj().Name() + "." + name
		}
	}
	return name
}
