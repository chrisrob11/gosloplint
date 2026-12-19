package dense // want `density: package dense is .*% comment in its function bodies \(\d+ comment lines in bodies to \d+ of code\), ceiling 20%: start with a.go, which has the most \(\d+ lines\): cut the 20 comments that narrate the next line \(line 5, 7, 14, 16, 23 and 15 more\); cut comments that restate the code or recount history, and keep short ones that say why \(a constraint, an invariant, a security reason\)`

// A0 does a thing.
func A0() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A1 does a thing.
func A1() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A2 does a thing.
func A2() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A3 does a thing.
func A3() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A4 does a thing.
func A4() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A5 does a thing.
func A5() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A6 does a thing.
func A6() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A7 does a thing.
func A7() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A8 does a thing.
func A8() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}

// A9 does a thing.
func A9() {
	// step 0
	_ = 0
	// step 1
	_ = 1
	_ = 0 // trailing comments are code
}
