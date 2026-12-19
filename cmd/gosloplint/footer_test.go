package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// TestWithFooter: the footer follows a run that found something, exit 3,
// and nothing else; the child's code is passed on.
func TestWithFooter(t *testing.T) {
	for _, tc := range []struct {
		script string
		code   int
		footer bool
	}{
		{`test "$` + childEnv + `" = 1 && exit 3`, 3, true},
		{"exit 0", 0, false},
		{"exit 1", 1, false},
		{"kill -9 $$", 1, false},
	} {
		var stderr bytes.Buffer
		code := withFooter(exec.Command("sh", "-c", tc.script), &stderr)
		if code != tc.code || strings.Contains(stderr.String(), footer) != tc.footer {
			t.Errorf("%s: %d, %q, want %d and footer %v", tc.script, code, stderr.String(), tc.code, tc.footer)
		}
	}
	var stderr bytes.Buffer
	if code := withFooter(exec.Command("/nonexistent/gosloplint"), &stderr); code != 1 || !strings.Contains(stderr.String(), "gosloplint: ") {
		t.Errorf("a child that cannot start: %d, %q, want 1 and the error", code, stderr.String())
	}
}

// TestNamed: findings printed as text start with the analyzer's name; as
// JSON, which names it apart, they are left alone.
func TestNamed(t *testing.T) {
	a := &analysis.Analyzer{Name: "steer", Doc: "steer: test", Run: func(pass *analysis.Pass) (any, error) {
		pass.Report(analysis.Diagnostic{Category: "alias", Message: "alias: m"})
		return nil, nil
	}}
	for _, text := range []bool{true, false} {
		var got string
		w := named([]*analysis.Analyzer{a}, func() bool { return text })[0]
		if _, err := w.Run(&analysis.Pass{Report: func(d analysis.Diagnostic) { got = d.Message }}); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "steer: alias: m", false: "alias: m"}[text]; got != want {
			t.Errorf("text %v: %q, want %q", text, got, want)
		}
	}
}

// TestTheBinaryPrintsTheFooterOnce: findings as text end with one footer
// line, and -json, which exits 0, has none.
func TestTheBinaryPrintsTheFooterOnce(t *testing.T) {
	bin := build(t)
	module(t)
	write(t, "b/b2.go", "package b\n\nfunc Third(x, y, z int) (int, error) {\n"+body+"\nfunc Fourth(x, y, z int) (int, error) {\n"+body)
	var stderr bytes.Buffer
	cmd := exec.Command(bin, "-dupl", "./b")
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := stderr.String()
	if exitCode(err) != 3 || strings.Count(out, footer) != 1 || !strings.HasSuffix(out, footer+"\n") ||
		strings.Count(out, ": dupl: lines ") < 2 {
		t.Errorf("gosloplint -dupl ./b = %d,\n%s\nwant 3, the findings named dupl, then one footer", exitCode(err), out)
	}
	stderr.Reset()
	cmd = exec.Command(bin, "-dupl", "-json", "./b")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil || strings.Contains(stderr.String(), footer) {
		t.Errorf("gosloplint -dupl -json ./b: %v, %q, want 0 and no footer", err, stderr.String())
	}
}
