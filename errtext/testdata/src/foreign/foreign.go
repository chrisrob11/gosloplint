package foreign // want package:`sentinels \[ErrMessageNotFound\] built \[\]`

import (
	"errors"
	"fmt"
	"strings"

	"example.com/store"
)

// ErrMessageNotFound is what a missing message is here.
var ErrMessageNotFound = errors.New("message not found")

// markRead turns the store's wording into this package's sentinel: the
// error matched is not that sentinel, and the store never returns it. From
// gastown's store.go.
func markRead(id string) error {
	err := store.Renew(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") { // want `no sentinel or error type in sight carries this text`
			return ErrMessageNotFound
		}
		if strings.Contains(err.Error(), "message not found") { // want `no sentinel or error type in sight carries this text`
			return ErrMessageNotFound
		}
		return fmt.Errorf("mark read: %w", err)
	}
	return nil
}

func lookup(id string) error { return fmt.Errorf("message %s not found", id) }

// lookup builds the text it is matched for.
func status(id string) int {
	if err := lookup(id); err != nil && strings.Contains(err.Error(), "not found") { // want `this package builds this text`
		return 404
	}
	return 200
}

// A type of the standard library carries these, and a program prints them.
func refs(err error) int {
	if strings.Contains(err.Error(), "exit status 1") { // want `an error type carries this: match it with var ee \*exec.ExitError; errors.As\(err, &ee\) && ee.ExitCode\(\) == 1, and where`
		return 0
	}
	if strings.Contains(err.Error(), "no such host") { // want `match it with var de \*net.DNSError; errors.As\(err, &de\) && de.IsNotFound`
		return 1
	}
	return 2
}
