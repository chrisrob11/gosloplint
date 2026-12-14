// Package caller uses the wrappers in app/other, which inherited
// lib.Writer.Unbounded's restriction by forwarding to it.
package caller

import "app/other"

func f(fk other.Fake, c *other.Counted) {
	fk.Unbounded() // want `other.Fake.Unbounded may be referenced only from app/allowed \(//gosloplint:only\), not from app/caller`
	c.Unbounded()  // want `other.Counted.Unbounded may be referenced only from app/allowed`
	fk.Bounded()
}

var _ = f
