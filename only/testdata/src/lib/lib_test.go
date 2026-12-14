package lib

import "testing"

// Not reported: the declaring package's tests are the declaring package.
func TestClear(t *testing.T) {
	Clear()
	(&Store{}).Raw()
	_ = Max
}
