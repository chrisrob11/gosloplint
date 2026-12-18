// Package hooks fixes the signatures of the callbacks it takes. A func
// type's result is not reported: the functions it holds are read where
// they are declared.
package hooks

// Hook takes a callback.
type Hook struct{ Run func() any }

// Register takes a callback too.
func Register(func() any) {}
