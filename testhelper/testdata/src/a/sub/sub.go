// Package sub is another package of the same module as a.
package sub

// Open is code under test in a sibling package.
func Open(name string) (int, error) { return len(name), nil }
