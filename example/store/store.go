// Package store is the example's storage layer: it owns its keys, its
// codes, and the one call that clears everything.
package store

import "log/slog"

// Space decodes keys into their parts.
type Space struct{}

// Unpack splits a key into its parts.
func (Space) Unpack(key []byte) ([]string, error) { return []string{string(key)}, nil }

// Future is a read that has been issued but not waited on.
type Future struct{}

// MustGet waits for the read.
func (Future) MustGet() []byte { return nil }

// Tx issues reads.
type Tx struct{}

// Get issues a read of key and returns its future.
func (Tx) Get(key string) Future { return Future{} }

// Code says why a store call failed; only store decides what one means.
type Code int

// The codes.
const (
	OK Code = iota
	Busy
)

// Table holds error templates keyed by code.
type Table map[int]string

// New fills the template of code with attrs.
func (Table) New(code int, attrs ...slog.Attr) error { return nil }

// ClearAll empties the store. Only store's own packages may call it.
//
//gosloplint:only store/...
func ClearAll() {}
