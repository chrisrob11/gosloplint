package shape

// synced is what a check in a test asks of a type.
type synced interface{ hasSynced() bool }

// pod has no methods here: the test adds what it needs.
type pod struct{ ready bool }

var _ = pod{}
