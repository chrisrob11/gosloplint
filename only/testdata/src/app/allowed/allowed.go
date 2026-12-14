// Package allowed is named by every directive, so nothing here is reported.
package allowed

import (
	l "lib"
)

func Run(s *l.Store, w l.Writer, r l.Root) l.Root {
	l.Clear()
	s.Raw()
	w.Unbounded()
	_ = l.Limit + l.Max
	_ = l.Registry
	_ = l.Handle{}
	_ = l.Box[int]{}.Take()
	return r
}

type holder struct{ root l.Root }

var _ = holder{}
