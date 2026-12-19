// Package scene is internal: every use of what it exports is in the module.
package scene

import "context"

// Key is the key type.
type Key struct{} // want `exported-key: Key is an exported context key type, so any package can read or overwrite its value: add a setter \(WithX\) beside From, which already reads it, make the two the only way in, and move any use of the key in another package to them \(export them if one needs them\), then unexport the key type$`

// From reads the scene.
func From(ctx context.Context) string {
	s, _ := ctx.Value(Key{}).(string)
	return s
}

// NameKey is a string key other packages of the module use.
const NameKey = "name" // want `basic-key: NameKey .* give it a named key type \(type CtxKey string\) and keep it exported so other packages can still use it, or unexport it behind`

// Name reads the name.
func Name(ctx context.Context) string {
	s, _ := ctx.Value(NameKey).(string)
	return s
}

// LoadAll is exported and unused here, so it may be dead.
func LoadAll() error {
	return load(context.Background()) // want `background: .*add ctx as the first parameter of LoadAll, .*\. Nothing in this package calls LoadAll: if nothing else in the module does, delete it instead$`
}

func load(ctx context.Context) error { return ctx.Err() }
