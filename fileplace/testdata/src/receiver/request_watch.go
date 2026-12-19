package shape

import "net/http"

// requestWatch is a request under way.
type requestWatch struct{ path string }

func (w *requestWatch) end() {}

// track is shape's, but its signature names http.Request, a word of
// request_watch.go, so it sits with the watch it starts. From magpie's
// Exporter.Begin(q usage.Request) in request.go.
func (s shape[T]) track(r *http.Request) any {
	return &requestWatch{path: r.URL.Path}
}
