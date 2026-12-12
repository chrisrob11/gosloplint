package dupa

import (
	"errors"
	"fmt"
)

var ErrGone = errors.New("record gone")

var errBusy = errors.New("busy")

var (
	ErrFull         = fmt.Errorf("queue full")
	ErrWrapped      = fmt.Errorf("wrapped: %w", ErrGone)
	_               = errors.New("record gone")
	ErrDynamic      = errors.New(fmt.Sprint("record gone"))
	notAnError      = "record gone"
	errA, errB      = errors.New("one"), errors.New("two")
	ErrEmpty        = errors.New(" . ")
)
