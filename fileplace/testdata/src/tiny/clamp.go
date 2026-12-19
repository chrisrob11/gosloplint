package tiny

// clamp is used from two files: no one of them is its home, so it stays in
// a file named for it.
func clamp(n int) int { return min(n, 10) }
