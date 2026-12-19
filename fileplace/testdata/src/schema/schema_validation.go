// Package schema is gh-aw's pkg/parser: a test file per topic of one
// schema, each named schema_<topic>_test.go.
package schema

// Validate validates s.
func Validate(s string) bool { return s != "" }
