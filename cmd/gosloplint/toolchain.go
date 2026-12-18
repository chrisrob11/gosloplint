package main

import (
	"errors"
	"fmt"
	"go/version"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

// newerGo matches the go/types error for a source file of a newer Go than
// the one gosloplint was built with, naming the version the file needs.
var newerGo = regexp.MustCompile(`requires newer Go version (go[0-9.]+)`)

// toolchainProblem is the message for a gosloplint built with Go built,
// run over packages that need Go need, or "" when built can read them: a
// build of an older Go release than need cannot type-check the newer
// release's standard library or packages that use its language.
func toolchainProblem(built, need string) string {
	if !version.IsValid(built) || !version.IsValid(need) || version.Compare(version.Lang(need), version.Lang(built)) <= 0 {
		return ""
	}
	at := "latest"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		at = bi.Main.Version
	}
	return fmt.Sprintf("gosloplint was built with %s and cannot read packages that need %s: rebuild it with the module's toolchain, in the module's directory: GOTOOLCHAIN=$(go env GOVERSION) go install github.com/chrisrob11/gosloplint/cmd/gosloplint@%s",
		built, need, at)
}

// checkToolchain is an error when the go command in dir runs a newer Go
// release than gosloplint was built with, which then fails on every
// package; nil when it does not, or when the go command cannot be run.
func checkToolchain(dir string) error {
	if msg := toolchainProblem(runtime.Version(), goVersion(dir)); msg != "" {
		return errors.New(msg)
	}
	return nil
}

// goVersion is the Go release the go command in dir runs, as go1.27.5, or
// "" when it cannot be run.
func goVersion(dir string) string {
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = dir
	out, _ := cmd.Output()
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// vetTool reports whether args are those go vet passes a -vettool: a
// .cfg file to analyze, or the -V and -flags queries. go vet's own
// toolchain picks the packages, so there is nothing to check.
func vetTool(args []string) bool {
	for _, a := range args {
		if strings.HasSuffix(a, ".cfg") || strings.HasPrefix(a, "-V") || a == "-flags" {
			return true
		}
	}
	return false
}
