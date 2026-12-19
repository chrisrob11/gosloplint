// Copyright 2024 The Fork Authors.

package fork

// second overrides upstream's first beside it, as a fork of the standard
// library keeps its own versions next to upstream's code: merging the two
// would make following upstream harder.
func second(in input) (int, error) {
	a := in.x + in.y*2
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
