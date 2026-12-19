// Package recipe is a package other modules can import, so a fix that
// changes what it exports must keep the old names working.
package recipe

import (
	"context"
	"errors"
)

// From etcd's client recipes: RLock and Dequeue are called from outside
// the module.
type RWMutex struct {
	ctx context.Context // want `struct-field: RWMutex keeps context.TODO in its field ctx, so its methods run under a context no caller can cancel or bound: take ctx as the first parameter of each method that needs it and delete the field\. A cancel would not reach waitDeleted, called here without ctx: each such function makes its own context, so pass ctx on to it too\. A call can now end early, so before a method returns because ctx ended, have it undo what it already did that others wait on \(a lock, a key, a claim\), under a context that has not ended, context.WithoutCancel\(ctx\) under a context.WithTimeout\. Other modules can import this package: if code outside this one calls an exported function you change, keep its signature, add a variant that takes ctx, have the old method call it with context.Background\(\), and mark the old one Deprecated:`
	pfx string
}

// NewRWMutex makes one.
func NewRWMutex(pfx string) *RWMutex { return &RWMutex{context.TODO(), pfx} }

// RLock locks it for reading.
func (m *RWMutex) RLock() error {
	if err := wait(m.ctx, m.pfx); err != nil {
		return err
	}
	return waitDeleted(m.pfx)
}

// waitDeleted waits under a context of its own, so a ctx given to RLock
// alone would not end the wait.
func waitDeleted(pfx string) error {
	ctx, cancel := context.WithCancel(context.Background()) // want `background: `
	defer cancel()
	return wait(ctx, pfx)
}

// From larkcli: embedders outside the package set the raw string, so a key
// of a new type alone would drop their scene.
const sceneKey = "lark_docs_scene" // want `basic-key: sceneKey is a context key of type string, .* \(SA1029\): nothing in this package sets it, so whatever does passes the raw "lark_docs_scene", maybe from outside this module\. Add an unexported key type .* with an exported setter .*, read the new key first, and keep falling back to the raw "lark_docs_scene" until every setter calls WithX`

func scene(ctx context.Context) string {
	s, _ := ctx.Value(sceneKey).(string)
	return s
}

// The other end: only written here.
var spanKey = "span" // want `basic-key: spanKey .* nothing in this package reads it, so whatever does passes the raw value, .* set both keys until every reader calls XFromContext`

func withSpan(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, spanKey, id)
}

// From prometheus: the setter is there, and readers outside the module use
// the key itself.
type QueryOrigin struct{} // want `exported-key: QueryOrigin is an exported context key type, .*: add an accessor \(XFromContext\) beside NewOriginContext, which already sets it, make the two the only way in.* Other modules can import this package, so mark the type Deprecated:`

// NewOriginContext sets where a query comes from.
func NewOriginContext(ctx context.Context, data map[string]any) context.Context {
	return context.WithValue(ctx, QueryOrigin{}, data)
}

func wait(ctx context.Context, pfx string) error { return errors.Join(ctx.Err(), errors.New(pfx)) }

var _, _ = scene, withSpan
