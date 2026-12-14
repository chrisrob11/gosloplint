package a

// Not reported: tests are skipped.
func testOnly(root Subspace, k []byte) {
	tup, err := root.Unpack(k)
	if err != nil {
		return
	}
	_ = tup[0]
}

var _ = testOnly
