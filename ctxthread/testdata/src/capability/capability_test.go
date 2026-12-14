package capability

import "txn"

// Not reported: tests are where a capability starts.
func nestedInTest(tx *txn.Tx) { _ = txn.Begin() }

var _ = nestedInTest
