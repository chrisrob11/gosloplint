package main

import (
	"strings"
	"testing"
)

// sloppyModule writes a module example.com/m holding files, keyed by path,
// and moves into it.
func sloppyModule(t *testing.T, files map[string]string) {
	t.Helper()
	t.Chdir(t.TempDir())
	write(t, "go.mod", "module example.com/m\n\ngo 1.22\n")
	for path, content := range files {
		write(t, path, content)
	}
}

// sloppyFinds runs exp sloppy with args and checks it reports exactly
// want, each a finding's line up to its message's start, and exits 1 when
// it does and 0 when want is empty.
func sloppyFinds(t *testing.T, want []string, args ...string) {
	t.Helper()
	code, out, errOut := expCmd(append([]string{"sloppy"}, args...)...)
	wantCode := 1
	if len(want) == 0 {
		wantCode = 0
	}
	if code != wantCode {
		t.Errorf("sloppy %v = %d, stderr %q, want %d:\n%s", args, code, errOut, wantCode, out)
	}
	finds(t, strings.Join(args, " "), out, want, nil)
	if got := strings.Count(out, "\n"); got != len(want) {
		t.Errorf("sloppy %v: %d findings, want %d:\n%s", args, got, len(want), out)
	}
}

func TestSloppyRejectsAnUnknownCheckAndABadTodoRef(t *testing.T) {
	sloppyModule(t, map[string]string{"a/a.go": "package a\n"})
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-checks", "errtext,nosuch"}, `unknown check "nosuch": the checks are errtext, ambient, gostray, boolparam, orphantodo, testhook`},
		{[]string{"-todo-ref", "("}, "-todo-ref: error parsing regexp"},
	} {
		code, out, errOut := expCmd(append(append([]string{"sloppy"}, tc.args...), "./...")...)
		if code != 1 || !strings.Contains(out+errOut, tc.want) {
			t.Errorf("sloppy %v = %d, %q, %q, want 1 and %q", tc.args, code, out, errOut, tc.want)
		}
	}
	sloppyFinds(t, nil, "./...")
}

func TestSloppyUsage(t *testing.T) {
	code, _, errOut := expCmd("sloppy", "-h")
	if code != 0 && code != 2 || !strings.Contains(errOut, "orphantodo") {
		t.Errorf("sloppy -h = %d, %q, want its usage", code, errOut)
	}
}
