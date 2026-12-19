// Package events holds an exported API that takes a payload map.
package events

// Not reported: the package's exported API takes this map type, so the
// builder is one of the payloads made for it.

type Event struct {
	Kind    string
	Payload map[string]interface{}
}

func DispatchFailedPayload(id, errMsg string) map[string]interface{} {
	return map[string]interface{}{"bead": id, "error": errMsg}
}
