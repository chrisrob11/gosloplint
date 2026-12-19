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

// UnsupportedError is ParseSchema's error for a construct it rejects.
type UnsupportedError struct{ Path string }

func (e *UnsupportedError) Error() string { return "unsupported " + e.Path }

// ParseSchema parses a schema.
func ParseSchema(s string) (*Doc, error) { return &Doc{Body: s}, nil }

// CyclePaths fails only on a broken internal invariant.
func CyclePaths(s string) ([]string, error) { return []string{s}, nil }

// NewGrant fails only when the system's random source does.
func NewGrant() (*Doc, error) { return &Doc{}, nil }

// ErrBadKey is the error Seal returns.
var ErrBadKey = errors.New("bad key")

func Seal(key string) (*Doc, error) {
	if key == "" {
		return nil, ErrBadKey
	}
	return &Doc{Body: key}, nil
}
