// Package literalsonly is analyzed with -scope=literals: a tenant in a
// comment is not read, and neither is an identifier.
package literalsonly

var tenant = "tenant" // want `string literal contains the banned word "tenant"`
