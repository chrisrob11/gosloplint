//go:build !js

package tiny

// Progress draws a spinner.
type Progress struct{ frames []string }

func newProgress() *Progress { return &Progress{frames: spinnerFrames()} }
