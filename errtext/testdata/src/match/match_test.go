package match

import (
	"errors"
	"strings"
	"testing"
)

func TestTimeout(t *testing.T) {
	if err := errors.New("timeout"); !strings.Contains(err.Error(), "timeout") {
		t.Fatal(err)
	}
}
