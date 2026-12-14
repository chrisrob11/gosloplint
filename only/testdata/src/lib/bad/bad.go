// Package bad holds directives that restrict nothing, each reported.
package bad

// want +1 `//gosloplint:only names no directories: write //gosloplint:only <dir-glob>`
//gosloplint:only
func noGlobs() {}

// want +1 `//gosloplint:only: glob "internal/../x" has a ".." segment`
//gosloplint:only internal/../x
func dotdot() {}

// want +1 `glob "a/.../b" has ... before its last segment`
//gosloplint:only a/.../b
func midSubtree() {}

// want +1 `//gosloplint:confine goes on a type declaration; notAType is not one`
//gosloplint:confine app
func notAType() {}

type s struct {
	// want +1 `//gosloplint:only is not in the doc comment of a declaration it can restrict`
	//gosloplint:only app
	field int
}

// want +1 `//gosloplint:only is not in the doc comment of a declaration it can restrict`
//gosloplint:only app
var a, b = 1, 2

// want +1 `//gosloplint:only is not in the doc comment of a declaration it can restrict`
//gosloplint:only app
var (
	c = 1
	d = 2
)

// Not a directive: another name that starts the same way.
//
//gosloplint:onlyx app
func other() {}

func body() {
	// want +1 `//gosloplint:confine is not in the doc comment of a declaration it can restrict`
	//gosloplint:confine app
	_ = 1
}

var _, _, _, _, _, _ = noGlobs, dotdot, midSubtree, notAType, other, body
var _ = s{}.field
var _, _, _, _ = a, b, c, d
