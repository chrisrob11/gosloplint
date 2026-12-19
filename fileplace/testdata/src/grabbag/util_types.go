package bag // want `grabbag: util_types.go holds the util types, and joinUtil, which no type of it declares or returns: move each function into the one file that calls it, or, where there is none, into a file named for what it does, and keep the types here`

// util_types.go holds, beside its types, an enum's values and a
// constructor, which serve them, and a function serving none: the types
// stay, the function moves.
type utilBox struct{ mode utilMode }

type utilMode int

const (
	utilTile utilMode = iota
	utilStack
)

func newUtilBox() utilBox { return utilBox{mode: utilTile} }

func joinUtil(a, b string) string { return a + b }
