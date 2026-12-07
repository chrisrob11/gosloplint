package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

func rankCmd(stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runExp(append([]string{"rank"}, args...), strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// TestRankOrdersByFanIn: in exportsModule, internal/lib has two importers
// and internal/aaa none; a file in no package and a summary line follow.
func TestRankOrdersByFanIn(t *testing.T) {
	exportsModule(t)
	in := "internal/aaa/aaa.go:3:6: lonely (linter)\n" +
		"elsewhere/x.go:1: no package\n" +
		"internal/lib/lib.go:8:6: unused\n" +
		"2 issues.\n" +
		"internal/lib/lib_test.go:5:1: in a test file\n"
	want := "fan-in 2 (2 direct) internal/lib/lib.go:8:6: unused\n" +
		"fan-in 2 (2 direct) internal/lib/lib_test.go:5:1: in a test file\n" +
		"fan-in 0 (0 direct) internal/aaa/aaa.go:3:6: lonely (linter)\n" +
		"fan-in ? elsewhere/x.go:1: no package\n" +
		"2 issues.\n"
	if code, out, errOut := rankCmd(in); code != 0 || out != want {
		t.Errorf("exp rank = %d, %q (stderr %q), want 0 and\n%s", code, out, errOut, want)
	}
	if code, out, _ := rankCmd("", "-tags", "extra"); code != 0 || out != "" {
		t.Errorf("exp rank of nothing = %d, %q, want 0 and nothing", code, out)
	}
}

func TestRankErrors(t *testing.T) {
	exportsModule(t)
	for _, args := range [][]string{{"-nope"}, {"./..."}} {
		if code, _, errOut := rankCmd("", args...); code != 2 || errOut == "" {
			t.Errorf("exp rank %v = %d, stderr %q, want 2 and a message", args, code, errOut)
		}
	}
	write(t, "internal/d/d.go", "package d\n\nimport _ \"example.com/m/missing\"\n")
	if code, _, errOut := rankCmd(""); code != 2 || !strings.Contains(errOut, "example.com/m/missing") {
		t.Errorf("an import of no package = %d, stderr %q, want 2 naming it", code, errOut)
	}
	g := importgraph.New([]*packages.Package{})
	if _, err := rank(g, strings.NewReader(strings.Repeat("x", 2<<20))); err == nil {
		t.Error("a line over the scanner's limit: no error")
	}
	if _, err := rank(g, failingReader{}); err == nil {
		t.Error("a failing reader: no error")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }
