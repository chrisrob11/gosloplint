package engine

import "example.com/mod/store"

// slowStorage decorates the storage for a test.
type slowStorage struct{ store.Storage }
