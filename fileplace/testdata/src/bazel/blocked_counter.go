package bazel // want `tiny: blocked_counter.go is 4 lines and declares no type: fold it into store.go \(\d+ lines\), the one file that uses it; BUILD.bazel lists blocked_counter.go: update its file lists in the same edit$`

// count is the row's number.
func count(rows map[string]int, id string) int { return rows[id] }
