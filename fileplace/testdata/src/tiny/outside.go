package tiny

// Outside is called only from other packages: folding it into a caller's
// file would move it out of this package.
func Outside() string { return "outside" }
