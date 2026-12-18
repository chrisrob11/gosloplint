//go:build !windows

package platform

type unixIPC struct{}

func (*unixIPC) Dial() error { return nil }

// New is declared again for windows, returning another type.
func New() IPC { return &unixIPC{} }
