package a

// Not reported: tests are skipped.
func inTest(tr Tx, ks []string) {
	for _, k := range ks {
		_ = tr.Get(k).MustGet()
	}
}

var _ = inTest
