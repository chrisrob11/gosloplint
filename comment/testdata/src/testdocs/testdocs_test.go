package testdocs

import "testing"

// From prometheus: a test has no contract to state; its doc says what the
// test proves and why, and the story of the bug goes to the commit.

// TestCompactionKeepsReferences verifies that compaction keeps the WAL // want `length: func comment is 9 lines, limit 8: say what behaviour the test proves and why it matters; cut the history, which belongs in the commit message, and the steps the body already shows, or exempt`
// declarations needed to replay samples after garbage collection and
// checkpointing. Previously, exemplar protection kept empty series
// without tombstones. GC could then assign an expiry below the last
// sample's timestamp, so checkpointing dropped the declaration while
// the sample still needed replay. Exemplar timestamps are not bounded
// by sample timestamps, so the declaration is also kept until the
// last exemplar's timestamp, including when the tombstone is replayed
// after a restart.
func TestCompactionKeepsReferences(t *testing.T) {}

// helper is no test: its doc is held to the contract. // want `length: func comment is 9 lines, limit 8: trim it to the contract`
// line 2
// line 3
// line 4
// line 5
// line 6
// line 7
// line 8
// line 9
func helper() {}

var _ = helper
