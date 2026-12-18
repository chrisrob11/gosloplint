// Package exportedkey has no context key type, so the fix for an exported
// key of a built-in type keeps it usable by other packages.
package exportedkey

import "context"

// SceneKey lets embedders set a scene.
const SceneKey = "scene" // want `basic-key: SceneKey is a context key of type string, which collides with any other package's key of that type and value \(SA1029\): give it a named key type \(type CtxKey string\) and keep it exported so other packages can still use it, or unexport it behind an exported setter and accessor`

// Scene reads the scene.
func Scene(ctx context.Context) string {
	s, _ := ctx.Value(SceneKey).(string)
	return s
}
