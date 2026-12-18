// Package conf stands in for a third-party module.
package conf

// Load fails on a bad source.
func Load(src string) (int, error) { return len(src), nil }
