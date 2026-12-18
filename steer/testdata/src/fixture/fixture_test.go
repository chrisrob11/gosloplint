package fixture

// fakeDialer makes dialer a seam for tests, not an interface hiding one
// type.
type fakeDialer struct{}

func (fakeDialer) Dial() Shape { return &Circle{} }
