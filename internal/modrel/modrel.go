// Package modrel finds a package's directory relative to the root of its
// module, the form dirglob globs are written in.
package modrel

import (
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
)

// PkgPath returns the import path of the directory of pass's package: an
// external test package (package foo_test) loses its _test suffix, since it
// lives in foo's directory.
func PkgPath(pass *analysis.Pass) string {
	path := pass.Pkg.Path()
	if strings.HasSuffix(pass.Pkg.Name(), "_test") {
		path = strings.TrimSuffix(path, "_test")
	}
	return path
}

// ModulePath returns the module path of pass's package: the driver's, else
// that of the nearest go.mod above the package's first file, when it is a
// prefix of the package path. "" when neither is known, as for a GOPATH
// package.
func ModulePath(pass *analysis.Pass) string {
	pkg := PkgPath(pass)
	if pass.Module != nil && pass.Module.Path != "" && within(pass.Module.Path, pkg) {
		return pass.Module.Path
	}
	if len(pass.Files) == 0 {
		return ""
	}
	m := goModAbove(filepath.Dir(pass.Fset.File(pass.Files[0].Pos()).Name()))
	if within(m, pkg) {
		return m
	}
	return ""
}

// Owns reports whether pkg is in the module of pass's package. With no
// module known, the import paths must share a root: github.com/org/repo
// under a host with a dot, else the first element.
func Owns(pass *analysis.Pass, pkg *types.Package) bool {
	if pkg == nil {
		return false
	}
	path := strings.TrimSuffix(pkg.Path(), "_test")
	if m := ModulePath(pass); m != "" {
		_, ok := Dir(m, path)
		return ok
	}
	return slices.Equal(root(path), root(PkgPath(pass)))
}

// root is the part of an import path that names its module.
func root(path string) []string {
	parts := strings.Split(path, "/")
	if !strings.Contains(parts[0], ".") {
		return parts[:1]
	}
	return parts[:min(3, len(parts))]
}

// Dir returns pkgPath's directory relative to module, "." for the module
// root, and false when pkgPath lies outside module. With module "", the
// directory is pkgPath itself.
func Dir(module, pkgPath string) (string, bool) {
	switch {
	case module == "":
		return pkgPath, true
	case pkgPath == module:
		return ".", true
	case strings.HasPrefix(pkgPath, module+"/"):
		return pkgPath[len(module)+1:], true
	}
	return "", false
}

func within(module, pkg string) bool {
	_, ok := Dir(module, pkg)
	return module != "" && ok
}

var goMods sync.Map // directory -> module path of the go.mod above it, or ""

// goModAbove returns the module path of the nearest go.mod at or above dir,
// or "".
func goModAbove(dir string) string {
	if v, ok := goMods.Load(dir); ok {
		return v.(string)
	}
	var m string
	if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		m = modfile.ModulePath(data)
	} else if parent := filepath.Dir(dir); parent != dir {
		m = goModAbove(parent)
	}
	goMods.Store(dir, m)
	return m
}
