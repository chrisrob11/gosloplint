package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheBinaryDispatches builds gosloplint: dupl as the first argument is
// the subcommand, anything else the multichecker, unchanged.
func TestTheBinaryDispatches(t *testing.T) {
	bin := build(t)
	module(t)
	write(t, "b/b2.go", "package b\n\nfunc Third(x, y, z int) (int, error) {\n"+body)
	out, err := exec.Command(bin, "dupl", "./b").Output()
	if code := exitCode(err); code != 1 || !strings.Contains(string(out), "b/b2.go:4:2: lines 4-16 duplicate lines 8-20 of b/b.go (Second)") {
		t.Errorf("gosloplint dupl ./b = %d, %q, want 1 and the copy", code, out)
	}
	out, err = exec.Command(bin, "-dupl", "./b").CombinedOutput()
	if code := exitCode(err); code != 3 || !strings.Contains(string(out), "b2.go:4:2: dupl: lines 4-16 duplicate lines 8-20 of b.go (Second)") {
		t.Errorf("gosloplint -dupl ./b = %d, %q, want the multichecker's 3 and the copy", code, out)
	}
	if out, err := exec.Command(bin, "layout").CombinedOutput(); exitCode(err) != 0 || len(out) != 0 {
		t.Errorf("gosloplint layout = %d, %q, want 0 and nothing: one module", exitCode(err), out)
	}
}

// TestTheBinaryHonoursIgnore: a directive suppresses the finding below it
// in the multichecker, under go vet and in the dupl subcommand, and one
// with no reason is reported.
func TestTheBinaryHonoursIgnore(t *testing.T) {
	bin := build(t)
	module(t)
	write(t, "b/b2.go", "package b\n\n//gosloplint:ignore dupl the copy is kept on purpose\nfunc Third(x, y, z int) (int, error) {\n"+body)
	for _, args := range [][]string{{"-dupl", "./b"}, {"dupl", "./b"}} {
		if out, err := exec.Command(bin, args...).CombinedOutput(); exitCode(err) != 0 {
			t.Errorf("gosloplint %v = %d, %q, want 0: the copy is ignored", args, exitCode(err), out)
		}
	}
	if out, err := exec.Command(bin, "baseline", "-o", "bl.json", "./b").CombinedOutput(); err != nil || strings.Contains(read(t, "bl.json"), "dupl") {
		t.Errorf("gosloplint baseline ./b: %v, %q, %s: want no dupl count", err, out, read(t, "bl.json"))
	}
	vet := exec.Command("go", "vet", "-vettool="+bin, "-dupl", "./b")
	if out, err := vet.CombinedOutput(); err != nil {
		t.Errorf("go vet -dupl ./b: %v, %q, want clean", err, out)
	}
	write(t, "b/b2.go", "package b\n\n//gosloplint:ignore dupl\nfunc Third(x, y, z int) (int, error) {\n"+body)
	out, err := exec.Command(bin, "-dupl", "./b").CombinedOutput()
	if code := exitCode(err); code != 3 || !strings.Contains(string(out), "b2.go:3:1: dupl: ignore: //gosloplint:ignore dupl needs a reason") ||
		!strings.Contains(string(out), "b2.go:5:2: dupl: lines") {
		t.Errorf("gosloplint -dupl ./b with no reason = %d, %q, want 3, the directive and the copy", code, out)
	}
}

// TestTheBinaryHonoursIgnoreAcrossPackages: dupl:cross suppresses a copy
// across packages at the later copy, is not stale to the dupl analyzer,
// which never reports one, and leaves a copy within the package reported.
func TestTheBinaryHonoursIgnoreAcrossPackages(t *testing.T) {
	bin := build(t)
	module(t)
	const directive = "//gosloplint:ignore dupl:cross b keeps its own copy of a\n"
	write(t, "b/b.go", strings.ReplaceAll(pkgHeader, "%s", "b")+"\n"+directive+"func Second(x, y, z int) (int, error) {\n"+body)
	if out, err := exec.Command(bin, "dupl", "./...").CombinedOutput(); exitCode(err) != 0 || len(out) != 0 {
		t.Errorf("gosloplint dupl ./... = %d, %q, want 0: the copy is ignored", exitCode(err), out)
	}
	if out, err := exec.Command(bin, "-dupl", "./...").CombinedOutput(); exitCode(err) != 0 {
		t.Errorf("gosloplint -dupl ./... = %d, %q, want 0: the directive is not stale", exitCode(err), out)
	}
	if out, err := exec.Command(bin, "baseline", "-o", "bl.json", "./...").CombinedOutput(); err != nil || strings.Contains(read(t, "bl.json"), "dupl") {
		t.Errorf("gosloplint baseline ./...: %v, %q, %s: want no dupl count", err, out, read(t, "bl.json"))
	}
	write(t, "b/b2.go", "package b\n\n"+directive+"func Third(x, y, z int) (int, error) {\n"+body)
	out, err := exec.Command(bin, "dupl", "./...").CombinedOutput()
	if code := exitCode(err); code != 1 || strings.Count(string(out), "\n") != 1 || !strings.Contains(string(out), "b/b2.go:5:2: lines 5-17 duplicate lines 9-21 of b/b.go (Second)") {
		t.Errorf("gosloplint dupl ./... = %d, %q, want 1 and only b2.go's copy of b.go", code, out)
	}
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}

// build builds gosloplint into a temporary directory; call it before moving
// out of the package's directory.
func build(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "gosloplint")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}
