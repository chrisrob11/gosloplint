package main

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestToolchainProblem(t *testing.T) {
	for _, tc := range []struct {
		built, need string
		want        bool
	}{
		{"go1.26.6", "go1.27.5", true},
		{"go1.26.6", "go1.27", true},
		{"go1.26.6", "go1.26.11", false},
		{"go1.27.0", "go1.26.1", false},
		{"devel go1.27-abcdef", "go1.27.5", false},
		{"go1.26.6", "", false},
	} {
		msg := toolchainProblem(tc.built, tc.need)
		if got := msg != ""; got != tc.want {
			t.Errorf("toolchainProblem(%q, %q) = %q, want a problem: %v", tc.built, tc.need, msg, tc.want)
		}
		if tc.want && !strings.Contains(msg, "GOTOOLCHAIN=$(go env GOVERSION) go install github.com/chrisrob11/gosloplint/cmd/gosloplint@") {
			t.Errorf("toolchainProblem(%q, %q) = %q, want the command that rebuilds it", tc.built, tc.need, msg)
		}
	}
}

func TestLoadErrorsNameANewerToolchain(t *testing.T) {
	pkgs := []*packages.Package{{Errors: []packages.Error{
		{Pos: "x.go:1:1", Msg: "undefined: y"},
		{Pos: "/go/src/internal/abi/abi.go:5:1", Msg: "package requires newer Go version go1.99 (application built with go1.26)"},
	}}}
	err := loadErrors("packages", pkgs)
	if err == nil || !strings.Contains(err.Error(), "cannot read packages that need go1.99: rebuild it") || strings.Contains(err.Error(), "undefined") {
		t.Errorf("loadErrors = %v, want only the toolchain problem", err)
	}
	if err := loadErrors("packages", []*packages.Package{{Errors: []packages.Error{{Msg: "undefined: y"}}}}); err == nil || !strings.HasPrefix(err.Error(), "loading packages:\n\t") || !strings.Contains(err.Error(), "undefined: y") {
		t.Errorf("loadErrors = %v, want the error listed", err)
	}
}

func TestVetTool(t *testing.T) {
	for args, want := range map[string]bool{
		"-V=full":                 true,
		"-flags":                  true,
		"/tmp/vet123/vet.cfg":     true,
		"./...":                   false,
		"-baseline bl.json ./...": false,
	} {
		if got := vetTool(strings.Fields(args)); got != want {
			t.Errorf("vetTool(%q) = %v, want %v", args, got, want)
		}
	}
}
