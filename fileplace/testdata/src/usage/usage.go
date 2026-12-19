// Package usage sums calls; its disk cache is keyed by its own source.
package usage

import "embed"

//go:embed usage.go rows_*.go
var rowSource embed.FS

// Totals are sums.
type Totals struct{ n int }

func (t *Totals) plus(d *Totals) { t.n += d.n }

var _ = rowSource
