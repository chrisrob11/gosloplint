// Package capnested is checked with -nested-only: only an opener inside a
// function that received the capability is reported.
package capnested

import "txn"

func entry(db txn.DB) error {
	return db.Transact(func(tr txn.Tx) error {
		return db.Transact(nil) // want `txn.DB.Transact opens a new txn.Tx where tr, one already received, is in scope`
	})
}

// An unnamed or blank capability parameter is not one in hand to use.
func unnamed(db txn.DB) error {
	return db.Transact(func(txn.Tx) error {
		return db.Transact(func(_ txn.Tx) error { return db.Transact(nil) })
	})
}

var _, _ = entry, unnamed
