// Package deep is below app/allowed, which a glob without /... does not
// cover.
package deep

import "lib"

func f(s *lib.Store) {
	s.Raw() // want `lib.Store.Raw may be referenced only from app/allowed \(//gosloplint:only\), not from app/allowed/deep`
}

var _ = f
