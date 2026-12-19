package gadget

// gadget_fake_test.go holds a fake the package's tests share: named for
// the package with _fake, as gastown's wasteland_fake_test.go is.
type fakeWidget struct{ widget }

var _ = fakeWidget{}
