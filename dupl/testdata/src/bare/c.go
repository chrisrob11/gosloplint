package fixture

// A reason that would fit any copy exempts nothing, as a missing one does.
//
//gosloplint:dupl-ok intentional
func third(in input) (int, error) {
	a := in.x + in.y*2 // want `lines 7-19 duplicate lines 8-20 of a.go \(first\)`
	if a > 10 {
		return a, nil
	}
	b := in.z + a
	for i := 0; i < b; i++ {
		a += i
	}
	if err := check(a); err != nil {
		return 0, err
	}
	b += a * 3
	return a + b, nil
}
