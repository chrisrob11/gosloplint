// Package a ranges over one-case tables outside a test file, which is not reported.
package a

// Sum ranges over one element.
func Sum() (n int) {
	for _, v := range []int{1} {
		n += v
	}
	return n
}
