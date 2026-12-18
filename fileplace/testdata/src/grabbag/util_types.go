package bag // want `grabbag: util_types.go has a grab-bag name`

// util_types.go holds a function too: not a file of types alone.
type utilBox struct{}

func newUtilBox() utilBox { return utilBox{} }
