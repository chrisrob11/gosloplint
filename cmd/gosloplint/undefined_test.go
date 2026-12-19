package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

// TestAnUndefinedNameIsTracedToItsBuildConstraint: the name a test uses is
// declared in a file for another build alone, as beads's bdp_front_test.go,
// without a build line, uses corpusToken of a //go:build cgo file.
func TestAnUndefinedNameIsTracedToItsBuildConstraint(t *testing.T) {
	bin := build(t)
	t.Chdir(t.TempDir())
	write(t, "go.mod", "module example.com/m\n\ngo 1.22\n")
	write(t, "a/a.go", "package a\n")
	write(t, "a/server_test.go", "//go:build special\n\npackage a\n\nfunc token() string { return \"x\" }\n")
	write(t, "a/front_test.go", "package a\n\nvar t1, t2 = token(), gone()\n")
	var stderr bytes.Buffer
	cmd := exec.Command(bin, "./a")
	cmd.Stderr = &stderr
	_ = cmd.Run()
	out := stderr.String()
	want := `front_test.go:3:14: undefined: token: server_test.go declares it, and "//go:build special" leaves that file out of this build: give this file the same constraint if it is only for that build, else declare token for this one too; or run gosloplint with the -tags, GOOS or CGO_ENABLED that file needs` + "\n"
	if !strings.Contains(out, want) || !strings.Contains(out, "undefined: gone\n") {
		t.Errorf("gosloplint ./a printed\n%s\nwant\n%s", out, want)
	}
}

func TestLineWriterEditsWholeLines(t *testing.T) {
	var b bytes.Buffer
	w := &lineWriter{w: &b, edit: strings.ToUpper}
	for _, s := range []string{"one\ntw", "o\n", "three"} {
		if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if err := w.flush(); err != nil || b.String() != "ONE\nTWO\nTHREE" {
		t.Errorf("wrote %q, %v", b.String(), err)
	}
}
