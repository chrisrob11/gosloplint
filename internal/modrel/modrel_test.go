package modrel_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/modrel"
)

func TestDir(t *testing.T) {
	for _, tc := range []struct {
		module, pkg, want string
		ok                bool
	}{
		{"", "a/b", "a/b", true},
		{"example.com/m", "example.com/m", ".", true},
		{"example.com/m", "example.com/m/internal/x", "internal/x", true},
		{"example.com/m", "example.com/mx/y", "", false},
		{"example.com/m", "other.org/y", "", false},
	} {
		got, ok := modrel.Dir(tc.module, tc.pkg)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Dir(%q, %q) = %q, %v, want %q, %v", tc.module, tc.pkg, got, ok, tc.want, tc.ok)
		}
	}
}

// pass returns a pass over one file in dir of a package with the given path
// and name.
func pass(t *testing.T, dir, path, name string) *analysis.Pass {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(dir, "x.go"), "package "+name, 0)
	if err != nil {
		t.Fatal(err)
	}
	return &analysis.Pass{Fset: fset, Files: []*ast.File{f}, Pkg: types.NewPackage(path, name)}
}

func TestModulePath(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "internal", "x")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := modrel.ModulePath(pass(t, sub, "example.com/m/internal/x", "x")); got != "example.com/m" {
		t.Errorf("go.mod above: ModulePath = %q, want example.com/m", got)
	}
	xtest := pass(t, sub, "example.com/m/internal/x_test", "x_test")
	if got := modrel.PkgPath(xtest); got != "example.com/m/internal/x" {
		t.Errorf("external test: PkgPath = %q, want the package under test's", got)
	}
	if got := modrel.ModulePath(xtest); got != "example.com/m" {
		t.Errorf("external test: ModulePath = %q, want example.com/m", got)
	}
	if got := modrel.ModulePath(pass(t, sub, "x", "x")); got != "" {
		t.Errorf("a go.mod whose module does not prefix the package: ModulePath = %q, want \"\"", got)
	}
	p := pass(t, sub, "driver.org/d/x", "x")
	p.Module = &analysis.Module{Path: "driver.org/d"}
	if got := modrel.ModulePath(p); got != "driver.org/d" {
		t.Errorf("the driver's module: ModulePath = %q, want driver.org/d", got)
	}
	empty := &analysis.Pass{Fset: token.NewFileSet(), Pkg: types.NewPackage("e", "e")}
	if got := modrel.ModulePath(empty); got != "" {
		t.Errorf("no files: ModulePath = %q, want \"\"", got)
	}
}

func TestOwns(t *testing.T) {
	p := pass(t, t.TempDir(), "driver.org/d/x_test", "x_test")
	p.Module = &analysis.Module{Path: "driver.org/d"}
	gopath := pass(t, t.TempDir(), "a/b", "b")
	for _, tc := range []struct {
		pass *analysis.Pass
		pkg  string
		want bool
	}{
		{p, "driver.org/d/x", true},
		{p, "driver.org/d/internal/y", true},
		{p, "driver.org/d/x_test", true},
		{p, "driver.org/dx", false},
		{p, "encoding/json", false},
		{gopath, "a/c", true},
		{gopath, "a", true},
		{gopath, "encoding/json", false},
		{pass(t, t.TempDir(), "example.com/org/repo/x", "x"), "example.com/org/repo", true},
		{pass(t, t.TempDir(), "example.com/org/repo/x", "x"), "example.com/org/other", false},
	} {
		if got := modrel.Owns(tc.pass, types.NewPackage(tc.pkg, "p")); got != tc.want {
			t.Errorf("Owns(%s, %s) = %v, want %v", modrel.PkgPath(tc.pass), tc.pkg, got, tc.want)
		}
	}
	if modrel.Owns(p, nil) {
		t.Error("Owns(nil) = true, want false: a builtin belongs to no module")
	}
}
