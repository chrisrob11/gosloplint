// Package layering holds one finding for each analyzer whose settings the
// plugin tests check reach it.
package layering

import (
	"errors"
	"log/slog"
)

type Codec struct{}

func (Codec) Decode(b []byte) ([]any, error) { return nil, nil }

func decode(c Codec, b []byte) any {
	parts, err := c.Decode(b)
	if err != nil {
		return nil
	}
	return parts[0]
}

type Promise struct{}

func (Promise) Await() int { return 0 }

type Client struct{}

func (Client) Load(k string) Promise { return Promise{} }

func loop(c Client, ks []string) {
	for _, k := range ks {
		_ = c.Load(k).Await()
	}
}

type Tx struct{}

func Begin() *Tx { return &Tx{} }

func nested(tx *Tx) { _ = Begin() }

var errClosed = errors.New("closed")

func decide(code int) bool { return code == 7 }

type Table map[int]string

func (Table) New(code int, attrs ...slog.Attr) error { return nil }

var table = Table{1: "{size} too big"}

func fill() error { return table.New(1) }

var _ = []any{decode, loop, nested, errClosed, decide, fill}
