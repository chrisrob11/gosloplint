package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/chrisrob11/gosloplint/internal/baseline"
)

// sentinelModule writes a module whose package a declares ErrGone, b an
// unexported copy of its message, c an exported one, and d a message only
// unexported sentinels share; a's test file declares another copy, which
// is not read. e matches a's and c's ErrGone and imports b, so b's error
// can meet them; f's unexported copy of the generic message meets neither.
// It moves into the module.
func sentinelModule(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	write(t, "go.mod", "module example.com/m\n\ngo 1.22\n")
	write(t, "a/a.go", "package a\n\nimport \"errors\"\n\nvar ErrGone = errors.New(\"record gone\")\n\nvar errBusy = errors.New(\"busy\")\n")
	write(t, "a/a_test.go", "package a\n\nimport \"errors\"\n\nvar ErrTestGone = errors.New(\"record gone\")\n")
	write(t, "b/b.go", "package b\n\nimport \"fmt\"\n\nvar errGone = fmt.Errorf(\"Record gone.\")\n")
	write(t, "c/c.go", "package c\n\nimport \"errors\"\n\nvar ErrGone = errors.New(\"record gone\")\n")
	write(t, "d/d.go", "package d\n\nimport \"errors\"\n\nvar errBusy = errors.New(\"busy\")\n")
	write(t, "e/e.go", "package e\n\nimport (\n\t\"errors\"\n\n\t\"example.com/m/a\"\n\t_ \"example.com/m/b\"\n\t\"example.com/m/c\"\n)\n\n"+
		"func Gone(err error) bool { return errors.Is(err, a.ErrGone) || errors.Is(err, c.ErrGone) }\n")
	write(t, "f/f.go", "package f\n\nimport \"errors\"\n\nvar errGone = errors.New(\"record gone\")\n")
}

func errtextCmd(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runErrtext(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

const (
	dupA = `a/a.go:5:5: ErrGone has the message "record gone" of example.com/m/c.ErrGone: errors.Is against one never matches the other; keep one and have the other package return or wrap it instead of declaring its own` + "\n"
	dupB = `b/b.go:5:5: errGone has the message "Record gone." of example.com/m/a.ErrGone, example.com/m/c.ErrGone: errors.Is against one never matches the other; return or wrap it (fmt.Errorf("...: %w", example.com/m/a.ErrGone)) instead of declaring a second` + "\n"
	dupC = `c/c.go:5:5: ErrGone has the message "record gone" of example.com/m/a.ErrGone: errors.Is against one never matches the other; keep one and have the other package return or wrap it instead of declaring its own` + "\n"
)

func TestErrtextReportsSentinelMessagesDeclaredInTwoPackages(t *testing.T) {
	sentinelModule(t)
	if code, out, errOut := errtextCmd("./..."); code != 1 || out != dupA+dupB+dupC {
		t.Fatalf("errtext ./... = %d, %q (stderr %q), want 1 and\n%s", code, out, errOut, dupA+dupB+dupC)
	}
	if code, out, _ := errtextCmd(); code != 1 || out != dupA+dupB+dupC {
		t.Errorf("errtext with no packages = %d, %q, want ./...", code, out)
	}
	if code, out, _ := errtextCmd("./a", "./d"); code != 0 || out != "" {
		t.Errorf("errtext ./a ./d = %d, %q, want 0 and nothing: only unexported sentinels share busy", code, out)
	}
}

// TestErrtextLeavesGenericPublicSentinelsApart: g and h, public packages
// no package matches together, each say "not found" on their own, and
// merging them would break their callers; internal/x and internal/y say "session not
// found" too, but one module owns both, so they are reported.
func TestErrtextLeavesGenericPublicSentinelsApart(t *testing.T) {
	sentinelModule(t)
	write(t, "g/g.go", "package g\n\nimport \"errors\"\n\nvar ErrNotFound = errors.New(\"not found\")\n")
	write(t, "h/h.go", "package h\n\nimport \"errors\"\n\nvar ErrNotFound = errors.New(\"not found\")\n")
	write(t, "internal/x/x.go", "package x\n\nimport \"errors\"\n\nvar ErrSessionNotFound = errors.New(\"session not found\")\n")
	write(t, "internal/y/y.go", "package y\n\nimport \"errors\"\n\nvar ErrSessionNotFound = errors.New(\"session not found\")\n")
	want := `internal/x/x.go:5:5: ErrSessionNotFound has the message "session not found" of example.com/m/internal/y.ErrSessionNotFound: errors.Is against one never matches the other; keep one and have the other package return or wrap it instead of declaring its own` + "\n" +
		`internal/y/y.go:5:5: ErrSessionNotFound has the message "session not found" of example.com/m/internal/x.ErrSessionNotFound: errors.Is against one never matches the other; keep one and have the other package return or wrap it instead of declaring its own` + "\n"
	if code, out, errOut := errtextCmd("./g", "./h", "./internal/..."); code != 1 || out != want {
		t.Errorf("errtext ./g ./h ./internal/... = %d, %q (stderr %q), want only the internal pair:\n%s", code, out, errOut, want)
	}
}

func TestErrtextHonoursIgnoreDirectives(t *testing.T) {
	sentinelModule(t)
	write(t, "b/b.go", "package b\n\nimport \"fmt\"\n\n//gosloplint:ignore errtext:dup b's callers never see this error\nvar errGone = fmt.Errorf(\"Record gone.\")\n")
	write(t, "c/c.go", "package c\n\nimport \"errors\"\n\n//gosloplint:ignore errtext:other not this check\nvar ErrGone = errors.New(\"record gone\")\n")
	if code, out, _ := errtextCmd("./..."); code != 1 || out != dupA+strings.Replace(dupC, "c/c.go:5:5", "c/c.go:6:5", 1) {
		t.Errorf("with directives = %d, %q, want a's and c's findings only", code, out)
	}
}

func TestErrtextBaseline(t *testing.T) {
	sentinelModule(t)
	writeBaseline(t, baseline.Counts{
		"example.com/m/a": {"errtext:dup": 1},
		"example.com/m/b": {"errtext:dup": 1},
	})
	code, out, errOut := errtextCmd("-baseline", "bl.json", "./...")
	if code != 1 || !strings.HasPrefix(out, strings.TrimSuffix(dupC, "\n")) || strings.Count(out, "\n") != 1 {
		t.Errorf("baseline holding a and b = %d, %q (stderr %q), want only c's finding", code, out, errOut)
	}
	writeBaseline(t, baseline.Counts{"example.com/m/a": {"errtext:dup": 1}, "example.com/m/b": {"errtext:dup": 1}, "example.com/m/c": {"errtext:dup": 1}})
	if code, out, _ := errtextCmd("-baseline", "bl.json", "./..."); code != 0 || out != "" {
		t.Errorf("baseline holding all = %d, %q, want 0 and nothing", code, out)
	}
}

func TestErrtextErrors(t *testing.T) {
	sentinelModule(t)
	for _, args := range [][]string{{"-nope"}, {"-baseline", "missing.json"}, {"./missing"}} {
		if code, _, errOut := errtextCmd(args...); code != 2 || errOut == "" {
			t.Errorf("%v = %d, stderr %q, want 2 and a message", args, code, errOut)
		}
	}
	if code, _, errOut := errtextCmd("-h"); code != 2 || !strings.Contains(errOut, "usage: gosloplint errtext") {
		t.Errorf("-h = %d, stderr %q, want its usage", code, errOut)
	}
}
