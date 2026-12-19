// Package restate holds one-line docs that repeat their function's name.
package restate

// Store holds bytes.
type Store struct{}

// SetRaw sets the relative key.
func (Store) SetRaw() {}

// ResetFailureCount sets the failure count back to zero.
func ResetFailureCount() {}

// Create creates.
func Create() {}

// ClearRangeRaw clears the relative ranges.
func ClearRangeRaw() {}

// GetUserID gets the user ID.
func GetUserID() {}

// Deliver delivers the message to the queue.
func Deliver() {}

// Close closes the input.
func Close() {}

// Open opens the file, then reads it.
func Open() {}

// Set sets the key under the lock so readers never see a partial write.
func Set() {}

// Get returns the value.
func Get() {}

// Add adds.
//
// It also logs.
func Add() {}

//nolint:unused // Remove removes.
func Remove() {}

// Other describes something else.
func Other() {}

// clearRaw clears the relative key.
func clearRaw() {}

var _ = clearRaw

// Screen is a terminal's.
type Screen struct{ cursor bool }

// HideCursor hides the cursor.
func (s *Screen) HideCursor() { s.cursor = false }
