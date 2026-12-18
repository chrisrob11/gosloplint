//go:build windows

package platform

type windowsIPC struct{}

func (*windowsIPC) Dial() error { return nil }

func New() IPC { return &windowsIPC{} }
