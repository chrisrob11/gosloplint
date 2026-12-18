package site

import "cycle"

// Build is the package built on cycle that its integration test drives.
func Build(name string) cycle.Lang { return cycle.Lang{Name: name} }
