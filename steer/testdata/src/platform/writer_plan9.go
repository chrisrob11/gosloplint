//go:build plan9

package platform

type directWriter struct{}

func (*directWriter) Write([]byte) error { return nil }
