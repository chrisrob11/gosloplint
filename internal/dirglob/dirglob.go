// Package dirglob matches module-relative package directories against globs
// made of whole path segments: a segment matches itself, * matches any one
// segment, and a final ... matches the directory before it and everything
// below. The module root is ".", and "..." alone matches every directory.
//
// Matching whole segments is the point: "internal/store" never matches
// internal/storefront, as a prefix or a pattern with a free "..." would.
package dirglob

import (
	"errors"
	"fmt"
	"strings"
)

// Valid reports what is wrong with glob, or nil.
func Valid(glob string) error {
	if glob == "" {
		return errors.New("empty glob")
	}
	if glob == "." || glob == "..." {
		return nil
	}
	segs := strings.Split(glob, "/")
	for i, s := range segs {
		switch {
		case s == "":
			return fmt.Errorf("glob %q has an empty path segment", glob)
		case s == "." || s == "..":
			return fmt.Errorf("glob %q has a %q segment: write directories relative to the module root", glob, s)
		case s == "..." && i != len(segs)-1:
			return fmt.Errorf("glob %q has ... before its last segment: ... matches a whole subtree, so it ends the glob", glob)
		case s != "..." && strings.Contains(s, "..."):
			return fmt.Errorf("glob %q has ... inside a segment: globs match whole segments", glob)
		case s != "*" && strings.Contains(s, "*"):
			return fmt.Errorf("glob %q has * inside a segment: * matches one whole segment", glob)
		}
	}
	return nil
}

// Match reports whether dir, module-relative with "/" separators, matches
// glob. A glob Valid rejects matches nothing.
func Match(glob, dir string) bool {
	if Valid(glob) != nil {
		return false
	}
	if glob == "..." {
		return true
	}
	if glob == "." || dir == "." {
		return glob == dir
	}
	g, d := strings.Split(glob, "/"), strings.Split(dir, "/")
	if g[len(g)-1] == "..." {
		g = g[:len(g)-1]
		if len(d) < len(g) {
			return false
		}
		d = d[:len(g)]
	}
	if len(g) != len(d) {
		return false
	}
	for i := range g {
		if g[i] != "*" && g[i] != d[i] {
			return false
		}
	}
	return true
}

// Any reports whether dir matches one of globs.
func Any(globs []string, dir string) bool {
	for _, g := range globs {
		if Match(g, dir) {
			return true
		}
	}
	return false
}
