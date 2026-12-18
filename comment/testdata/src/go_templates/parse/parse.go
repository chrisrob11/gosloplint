// Package parse sits under go_templates, a directory forking the standard
// library's templates: its comments are upstream's, so none is reported,
// even in a file of the fork that carries no header of its own.
package parse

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
