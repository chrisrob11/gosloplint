// Package rail exports a second name no other package of the module uses:
// the fix is to delete it. From tuios' rail_view.go.
package rail

type OS struct{ at int }

func (o *OS) RailWheel(d int) bool { return o.scrollAt(d) } // want `alias: OS.RailWheel only calls the unexported OS.scrollAt, .* and no other package of the module names RailWheel: delete it and call scrollAt`

func (o *OS) scrollAt(d int) bool {
	o.at += d
	return o.at > 0
}
