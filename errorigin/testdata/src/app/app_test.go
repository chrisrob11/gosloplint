package app

import "errors"

// Not reported: tests make errors to drive the code.
var errTest = errors.New("test")

type fakeError struct{}

func (fakeError) Error() string { return "fake" }
