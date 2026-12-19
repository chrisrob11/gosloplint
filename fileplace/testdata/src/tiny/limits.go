package tiny // want `tiny: limits.go is \d+ lines and declares no type: fold it into engine.go \(\d+ lines\), the one file that uses it`

// limits.go holds constants of different types and first words: no
// concern holds them together.
const (
	maxRetries   = 3
	defaultLabel = "x"
)
