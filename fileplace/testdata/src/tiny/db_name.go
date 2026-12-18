package tiny

// db_name.go has a test file of its own, db_name_test.go: folding it into
// another file would orphan the test.
func sanitizeDBName(name string) string { return name }
