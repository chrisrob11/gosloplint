// Package txn is the capability the capability tests check: a transaction.
package txn

type Tx struct{}

func (*Tx) Commit() error { return nil }

type DB struct{}

func (DB) Transact(f func(Tx) error) error      { return nil }
func (DB) ReadTransact(f func(*Tx) error) error { return nil }

// Begin is an opener that is a function.
func Begin() *Tx { return &Tx{} }

// Peek is not an opener.
func (DB) Peek() error { return nil }
