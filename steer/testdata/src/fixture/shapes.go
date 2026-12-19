package fixture

import (
	"encoding/json"
	"text/template"
	"time"
)

type backup struct {
	Last  time.Time
	Count int
}

// backupStatus writes a null for no backup yet, and leaves the key out when
// there is no store: a reader tells the two apart, which no one struct field
// does. Not reported. From beads' backup_cap.go.
func backupStatus(b *backup) map[string]any {
	if b == nil {
		return map[string]any{"enabled": false}
	}
	if b.Count == 0 {
		return map[string]any{"enabled": true, "last": nil}
	}
	return map[string]any{"enabled": true, "last": b.Last}
}

// peer's fields can each be missing: the message says what the struct must
// keep.
func peer(id string, port int) map[string]any { // want `returns-any-shape: peer .* know its fields; "port" is not set on every path, so make such a field a pointer with omitempty, or a reader sees a zero value where the key was missing$`
	out := map[string]any{"id": id}
	if port > 0 {
		out["port"] = port
	}
	return out
}

// cursor's next is always there, null at the end.
func cursor(items []string) map[string]any { // want `returns-any-shape: cursor .* know its fields; "next" can be null, so make it a pointer without omitempty$`
	if len(items) == 0 {
		return map[string]any{"items": items, "next": nil}
	}
	return map[string]any{"items": items, "next": items[0]}
}

// pluginFuncs is looked up by name. Not reported. From magpie's agentplug.go.
func pluginFuncs() map[string]any {
	return map[string]any{"upper": func(s string) string { return s }, "version": "1"}
}

// choiceSchema is a JSON Schema: an open vocabulary. Not reported.
func choiceSchema(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": []string{"a", "b"}}
}

// object is this package's name for a JSON object. Not reported.
type object = map[string]any

func labelled(name string) object { return object{"name": name} }

// pageData backs a template that reads {{.title}}. Not reported.
func pageData(title string) map[string]any { return map[string]any{"title": title} }

func renderPage(t *template.Template, title string) error { return t.Execute(nil, pageData(title)) }

// storeFields' caller returns its own map[string]any, through a local: the
// caller's signature dictates the map. Not reported. From etcd's verify.go.
func storeFields(n int) (map[string]any, error) { return map[string]any{"index": n}, nil }

func readFields(n int) (map[string]any, error) {
	fields, err := storeFields(n)
	if err != nil {
		return nil, err
	}
	return fields, nil
}

// history's type is declared in the function: no signature can name it until
// it moves. From open-code-review's history.go.
func history(n int) any { // want `returns-any: history returns any, but every value it returns is entry, whose type entry is declared inside a function: move the type to package level, then return entry`
	type entry struct{ N int }
	return entry{N: n}
}

// decodeTop fills its named result from JSON. Not reported.
func decodeTop(b []byte) (top any, err error) {
	err = json.Unmarshal(b, &top)
	return
}
