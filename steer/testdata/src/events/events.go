// Package events holds an exported API that takes a payload map.
package events

import "encoding/json"

type Event struct {
	Kind    string
	Payload map[string]interface{}
}

// Not reported: exported and never called here, so its callers elsewhere
// put what it builds in the map the package's exported API takes.
func DispatchFailedPayload(id, errMsg string) map[string]interface{} {
	return map[string]interface{}{"bead": id, "error": errMsg}
}

// Reported: its only caller is here and encodes it, so Event.Payload, a map
// it never reaches, does not dictate its type.
func statusBody(id, state string) map[string]interface{} { // want `statusBody returns map\[string\]interface\{\} built under fixed keys \("id", "state"\)`
	return map[string]interface{}{"id": id, "state": state}
}

// Reported: exported, but called here, where it does not reach the API.
func HealthBody(ok bool) map[string]interface{} { // want `HealthBody returns map\[string\]interface\{\} built under fixed keys \("ok"\)`
	return map[string]interface{}{"ok": ok}
}

func encode() ([]byte, error) {
	if b, err := json.Marshal(HealthBody(true)); err != nil {
		return b, err
	}
	return json.Marshal(statusBody("a", "up"))
}

// Not reported: walk puts the result in place of the generic node it was
// given, so it must stay a map.
func merge(node map[string]interface{}) (map[string]interface{}, bool) {
	props, ok := node["allOf"].([]interface{})
	if !ok {
		return nil, false
	}
	return map[string]interface{}{"type": "object", "properties": props}, true
}

func walk(node map[string]interface{}) interface{} {
	if merged, ok := merge(node); ok {
		node = merged
	}
	return node["properties"]
}
