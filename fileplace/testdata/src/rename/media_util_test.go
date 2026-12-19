package rename // want `grabbag: media_util_test.go has a grab-bag name: its tests use media.go alone: rename it media_test.go, or name it for the behaviour its tests share`

import "testing"

// The name offered keeps _test.go, or go test would stop running these.
func TestMediaEmpty(t *testing.T) {
	if got := Media(); got != "" {
		t.Errorf("Media() = %q, want empty", got)
	}
}

func TestMediaTwice(t *testing.T) {
	if Media() != Media()+"" {
		t.Error("Media differs between calls")
	}
}
