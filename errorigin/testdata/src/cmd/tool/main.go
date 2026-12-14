// Package main under cmd/tool is not allowed, so it is checked too.
package main

import "errors"

func main() { _ = errors.New("usage") } // want `errors.New originates an error outside the packages allowed to \(errs/...\): use their constructors`
