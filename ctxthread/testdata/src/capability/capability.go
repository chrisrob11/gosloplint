package capability

import (
	"context"

	"txn"
)

type store struct{ db txn.DB }

func (s *store) Write() error {
	return s.db.Transact(func(tr txn.Tx) error { // want `txn.DB.Transact creates a txn.Tx from nothing: take one from the caller`
		return s.db.ReadTransact(func(*txn.Tx) error { return nil }) // want `txn.DB.ReadTransact opens a new txn.Tx where tr, one already received, is in scope`
	})
}

func (s *store) SaveInTx(tx *txn.Tx) error {
	t := txn.Begin() // want `txn.Begin opens a new txn.Tx where tx, one already received, is in scope`
	_ = t
	return func() error {
		return s.db.Transact(nil) // want `txn.DB.Transact opens a new txn.Tx where tx`
	}()
}

func begin() *txn.Tx {
	return txn.Begin() // want `txn.Begin creates a txn.Tx from nothing`
}

// The shapes below are not reported.

func uses(tx *txn.Tx) error { return tx.Commit() }

func notAnOpener(db txn.DB) error { return db.Peek() }

// In capability mode the context checks do not run.
type holder struct{ ctx context.Context }

func background() context.Context { return context.Background() }

var _ = []any{begin, uses, notAnOpener, holder{}, background}
