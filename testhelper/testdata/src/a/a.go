package a

import (
	"errors"
	"testing"
)

// Doc is what Parse builds.
type Doc struct{ Body string }

// Parse is code under test: its error cases are what a test asserts.
func Parse(s string) (*Doc, error) { return &Doc{Body: s}, nil }

// Store is code under test with methods that fail.
type Store struct{}

// Get looks a row up.
func (*Store) Get(id string) (string, error) { return id, nil }

// Decode, Spec and Load are code under test whose error cases tests assert
// directly.
func Decode(s string) (*Doc, error) { return &Doc{Body: s}, nil }

// Spec parses a device spec.
func Spec(s string) (*Doc, error) { return &Doc{Body: s}, nil }

// Load loads a doc.
func Load(s string) (*Doc, error) { return &Doc{Body: s}, nil }

// ErrEmpty is Load's error for an empty input.
var ErrEmpty = errors.New("empty")

// Count cannot fail.
func Count(s string) int { return len(s) }

// Not reported: a must helper outside a _test.go file is not a test helper
// this analyzer judges.
func mustProd(t *testing.T) int {
	if _, err := Parse("x"); err != nil {
		t.Fatal(err)
	}
	return 1
}

var _ = mustProd
