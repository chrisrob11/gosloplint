package schema

import "testing"

// A benchmark named for what it runs, under a word the code spells Cut.
func BenchmarkTrimCutter(b *testing.B) { _ = Cut("ab", 1) }
