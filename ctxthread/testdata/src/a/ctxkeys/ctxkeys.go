// Package ctxkeys declares a context key other packages of its module read.
package ctxkeys

type replacerKey struct{}

// ReplacerKey is the key the replacer is stored under.
var ReplacerKey = replacerKey{}
