package engine

import "example.com/mod/store"

// Run reads the storage it is given.
func Run(s store.Storage) int { return s.Get() }
