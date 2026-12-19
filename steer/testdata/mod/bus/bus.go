package bus

import "example.com/mod/render"

type Event struct {
	Kind    string
	Payload any
	Trace   any
}

func Publish(Event) {}

// created's map is read back as one by another package, out of the event.
// Not reported. From multica's issue events.
func created(id, title string) map[string]any { return map[string]any{"id": id, "title": title} }

// traced is put in a field no code reads as a map.
func traced(id, span string) map[string]any { // want `returns-any-shape: traced returns map\[string\]any built under fixed keys \("id", "span"\)`
	return map[string]any{"id": id, "span": span}
}

func Create(id, title string) {
	Publish(Event{Kind: "created", Payload: created(id, title), Trace: traced(id, title)})
}

// labelled's map is asserted by the function of another package it is given
// to. Not reported.
func labelled(id string) map[string]any { return map[string]any{"id": id, "label": "x"} }

func Label(id string) string { return render.Label(labelled(id)) }
