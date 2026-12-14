// Package errcode is a templated error constructor: a table of templates
// keyed by code, filled by New.
package errcode

import "log/slog"

type Spec struct {
	Name    string
	Message string
}

type Table[C comparable] map[C]Spec

func (t Table[C]) New(code C, op string, err error, attrs ...slog.Attr) error { return nil }

// Wrap is not the constructor.
func (t Table[C]) Wrap(code C, attrs ...slog.Attr) error { return nil }
