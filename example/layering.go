package slop

import (
	"fmt"
	"log/slog"

	"example.com/slop/store"
)

// Keys skips a key it cannot decode without a sign, then reads it by
// position: after a layout change every key is skipped.
func Keys(s store.Space, raw [][]byte) []string {
	var out []string
	for _, k := range raw {
		tup, err := s.Unpack(k)
		if err != nil {
			continue
		}
		out = append(out, tup[0])
	}
	return out
}

// Fetch waits on each read before issuing the next.
func Fetch(tr store.Tx, keys []string) {
	for _, k := range keys {
		_ = tr.Get(k).MustGet()
	}
}

// Wipe calls what store restricts to itself.
func Wipe() { store.ClearAll() }

// Retry decides what a store code means, which only store should.
func Retry(code store.Code) bool { return code == store.Busy }

var codes = store.Table{1: "{size} is over {limit}"}

// TooBig passes one of its template's two fields.
func TooBig(n int) error { return codes.New(1, slog.Int("size", n)) }

// Parse makes an error outside the packages allowed to.
func Parse(line int) error { return fmt.Errorf("parse: line %d", line) }
