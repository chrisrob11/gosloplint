package main

import (
	"strings"
	"testing"
)

const (
	minority = "fmt.Errorf builds a constant error, while 9 of the package's 11 constant errors use errors.New: use errors.New"
	sentinel = `errors.New builds the error "gone" afresh, but the package declares it as ErrGone: return ErrGone, so errors.Is matches it`
)

func TestDriftConstantErrors(t *testing.T) {
	slopModule(t)
	for _, tc := range []struct {
		args     []string
		minority bool
	}{
		{nil, true},
		{[]string{"-drift-share", "0.15"}, false},
		{[]string{"-drift-share", "0.2", "-drift-min", "12"}, false},
		{[]string{"-drift-min", "11"}, true},
	} {
		code, out, errOut := expCmd(append(append([]string{"drift"}, tc.args...), "./...")...)
		if code != 1 {
			t.Errorf("drift %v = %d, stderr %q, want 1", tc.args, code, errOut)
		}
		want, not := []string{"internal/e/e.go:23:25: " + sentinel + " (fan-in 0, 0 direct)"}, []string{"e2.go", `fmt.Errorf("g`, "e.go:27:", "e.go:30:"}
		if tc.minority {
			want = append(want, "internal/e/e.go:19:25: "+minority+" (fan-in 0, 0 direct)")
		} else {
			not = append(not, minority)
		}
		finds(t, strings.Join(tc.args, " "), out, want, not)
		if got := strings.Count(out, "\n"); got != len(want) {
			t.Errorf("drift %v: %d findings, want %d:\n%s", tc.args, got, len(want), out)
		}
	}
	if code, out, _ := expCmd("drift", "./internal/e2", "./internal/p"); code != 0 || out != "" {
		t.Errorf("drift on an errors.New minority = %d, %q, want 0 and nothing", code, out)
	}
}
