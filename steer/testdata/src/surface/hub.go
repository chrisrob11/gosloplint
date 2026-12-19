package surface

func (h *Hub) publish(s string) { h.n += len(s) }

func (h *Hub) count(all bool) int {
	if all {
		return h.n
	}
	return 0
}

func parse(s string) (int, bool) { return len(s), s != "" }

func conflict(err error) bool { return err != nil }

// Reset sits among the package's own functions, so it is a second name.
func (h *Hub) Reset() { h.reset() } // want `twin-wrapper: Hub.Reset only calls Hub.reset`

func (h *Hub) reset() { h.n = 0 }
