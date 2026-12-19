// Copyright 2011 The Go Authors. All rights reserved.

package fork

// helper.go keeps upstream's name and layout: a fork of the standard
// library follows upstream's files, so it can take upstream's changes.
func parseFiles(names ...string) int { return len(names) }
