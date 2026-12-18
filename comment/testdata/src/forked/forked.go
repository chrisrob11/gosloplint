// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package forked is a copy of a standard library package: its comments are
// upstream's, written as the Go authors write them, so none is reported.
package forked

// Pipe reads a pipeline.
func Pipe(next func() int) int {
	v := next()
	// Since space is a token, we need 3-token look-ahead here in the worst
	// case: in "$x foo" we need to read "foo" (as opposed to ":=") to know
	// that $x is an argument variable rather than a declaration. So
	// remember the token adjacent to the variable.
	after := next()
	peek := next()
	return v + after + peek
}
