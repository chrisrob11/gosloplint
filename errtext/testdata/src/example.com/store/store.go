package store // want package:`sentinels \[ErrLocked ErrMissing ErrExists\] built \["lease expired on" "not found" "shard is offline" "store: hidden" "store: key already exists" "store: record is locked by another writer" "write conflict on key"\]`

import (
	"errors"
	"fmt"
)

// ErrLocked is a sentinel an importer can match with errors.Is.
var ErrLocked = errors.New("store: record is locked by another writer")

// ErrMissing and ErrExists are sentinels too, but "not found" and
// "already exists" are in the messages of many producers: an importer's
// match of them is not taken to mean these.
var (
	ErrMissing = errors.New("not found")
	ErrExists  = errors.New("store: key already exists")
)

// errHidden is unexported: an importer cannot name it.
var errHidden = errors.New("store: hidden")

// Renew builds an error with no sentinel behind it.
func Renew(id string) error {
	if id == "" {
		return errHidden
	}
	return fmt.Errorf("lease expired on %s", id)
}

// UnknownWord is wording an importer matches by name: it should be a
// sentinel.
const UnknownWord = "unknown rule word"

// Scan builds a text example.com/cache builds too.
func Scan() error { return errors.New("shard is offline") }

// ConflictError builds its text in its Error method.
type ConflictError struct{ Key string }

func (e *ConflictError) Error() string { return "write conflict on key " + e.Key }
