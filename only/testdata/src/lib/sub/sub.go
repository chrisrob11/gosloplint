// Package sub is below lib, which lib/... allows for Clear only.
package sub

import "lib"

func f(s *lib.Store) {
	lib.Clear() // allowed by lib/...
	s.Raw()     // want `lib.Store.Raw may be referenced only from app/allowed \(//gosloplint:only\), not from lib/sub`
}

var _ = f
