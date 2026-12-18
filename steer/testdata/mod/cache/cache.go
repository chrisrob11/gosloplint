// Package cache's Cache has one implementation anywhere in the module:
// reported.
package cache

type Cache interface{ Get(key string) string }

type MemCache struct{}

func (*MemCache) Get(string) string { return "" }

func NewCache() Cache { return &MemCache{} } // want `sole-implementation: NewCache returns the interface Cache, which only \*MemCache implements in this package: return \*MemCache, and declare the interface`
