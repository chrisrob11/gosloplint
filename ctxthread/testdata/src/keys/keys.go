// Package keys has a context key type already, which the fix for a key of
// a built-in type points to.
package keys

import "context"

// CtxKey is the type of this package's context keys.
type CtxKey string

// ReplacerCtxKey is a key of the package's own type: not reported.
const ReplacerCtxKey CtxKey = "replacer"

// MatcherNameCtxKey is exported for other packages, but is a plain string:
// reported once, at its declaration, however many places use it.
const MatcherNameCtxKey = "matcher_name" // want `basic-key: MatcherNameCtxKey is a context key of type string, which collides with any other package's key of that type and value \(SA1029\): give it the key type CtxKey the code already has \(const MatcherNameCtxKey CtxKey = \.\.\.\), so every use keeps working`

// WithMatcherName stores the matcher name.
func WithMatcherName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, MatcherNameCtxKey, name)
}

// MatcherName reads the matcher name.
func MatcherName(ctx context.Context) string {
	name, _ := ctx.Value(MatcherNameCtxKey).(string)
	return name
}

// Replacer reads the replacer.
func Replacer(ctx context.Context) string {
	r, _ := ctx.Value(ReplacerCtxKey).(string) // want `exported-key: ctx.Value\(ReplacerCtxKey\) is read through an accessor`
	return r
}

// A literal key is reported where it is, pointing to the same type.
func Scene(ctx context.Context) string {
	s, _ := ctx.Value("scene").(string) // want `basic-key: ctx.Value\("scene"\) uses a key of type string, which collides with any other package's key of that type and value \(SA1029\): use the key type CtxKey the code already has`
	return s
}
