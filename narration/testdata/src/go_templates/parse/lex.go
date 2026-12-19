// Package parse forks the standard library: its comments are upstream's,
// and are not read.
package parse

// isSpace reports whether r is a space. For simplicity, only ASCII
// does the job; we just skip the rest.
func isSpace(r rune) bool { return r == ' ' }

var _ = isSpace
