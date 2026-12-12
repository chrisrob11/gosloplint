package dupb

import "errors"

var errGone = errors.New("Record gone.")

var ErrTimeout = errors.New("timeout")

var errBusy = errors.New("busy")

func local() error {
	errFull := errors.New("queue full")
	return errFull
}
