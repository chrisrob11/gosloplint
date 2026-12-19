package usage

// limit lives outside rowSource's files, so a change to it changes no key.
func limit(n int) int { return min(n, rowMax()) }
