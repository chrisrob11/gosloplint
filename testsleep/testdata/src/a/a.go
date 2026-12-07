// Package a sleeps outside a test file, which is not reported.
package a

import "time"

// Wait sleeps in production code.
func Wait() { time.Sleep(time.Millisecond) }
