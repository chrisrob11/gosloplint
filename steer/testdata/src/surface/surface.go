package surface

// The exported surface another module builds on: every function here is one
// call of the package's own. From multica's extension_api.go.

type Hub struct{ n int }

func (h *Hub) Publish(s string) { h.publish(s) }

func (h *Hub) Size() int { return h.count(true) }

func Parse(s string) (int, bool) { return parse(s) }

func Conflict(err error) bool { return conflict(err) }
