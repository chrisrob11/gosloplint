// Package platform builds one implementation of each interface per
// platform: the interface is what lets New differ, so nothing is reported.
package platform

// IPC is implemented once per platform.
type IPC interface{ Dial() error }

// Writer has a second implementation in a file built only on plan9.
type Writer interface{ Write([]byte) error }

type bufWriter struct{}

func (*bufWriter) Write([]byte) error { return nil }

// NewWriter returns the one Writer of this build.
func NewWriter() Writer { return &bufWriter{} }
