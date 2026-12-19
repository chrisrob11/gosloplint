// Package snap takes snapshots as maps that the lessons package reads by
// path, out of an event of its own type that a third package fills.
package snap

// Event is one change.
type Event struct {
	Data map[string]any
	Size any
}

type keys struct{ preset, leader string }

// From tuios: lessons.Lookup walks to "from.preset" one map at a time, and
// a struct under "from" would end the walk in silence.
func (k keys) toMap() map[string]any { // want `returns-any-shape: keys.toMap .* know its fields\. This map goes into another map under a key: if code asserts the values of that one to map\[string\]any \(here lessons.Lookup and lessons.Switched walk maps key by key\), a struct is passed over in silence, so then keep the map$`
	return map[string]any{"preset": k.preset, "leader": k.leader}
}

type files struct{ dir, cursor string }

// The same, assigned under a key.
func (f files) toMap() map[string]any { // want `returns-any-shape: files.toMap .* This map goes into another map under a key`
	return map[string]any{"dir": f.dir, "cursor": f.cursor}
}

// Not put into another map.
func size(w, h int) map[string]any { // want `returns-any-shape: size .* know its fields$`
	return map[string]any{"w": w, "h": h}
}

// Diff is the event between two presets.
func Diff(from, to, dir string) Event {
	data := map[string]any{"from": keys{preset: from}.toMap(), "to": keys{preset: to}.toMap()}
	data["files"] = files{dir: dir}.toMap()
	return Event{Data: data}
}

// Resized is the event of a new size.
func Resized(w, h int) Event { return Event{Size: size(w, h)} }
