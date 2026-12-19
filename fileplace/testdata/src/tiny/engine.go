package tiny

// engine is the one caller of the small files that are to be folded.
type engine struct{ n int }

func (e *engine) run() string {
	e.n = twice(flagBits) + flagPair + maxRetries + clamp(e.n)
	return defaultLabel
}
