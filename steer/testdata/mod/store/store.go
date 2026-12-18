// Package store's Storage has one implementation here and a test double
// in engine's tests that embeds it: a seam, so NewStorage is not reported.
package store

type Storage interface {
	Get() int
	Put(int)
}

type db struct{}

func (*db) Get() int { return 0 }
func (*db) Put(int)  {}

func NewStorage() Storage { return &db{} }
