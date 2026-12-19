package usage

// FakeClock, for other packages' tests, sets the clock.
func FakeClock(n int) func() { clock = n; return func() { clock = 0 } }
