// Package other is outside every directive.
package other

import (
	"lib"
	store "lib" // a second import name resolves to the same symbols
)

func calls(s *lib.Store, w lib.Writer) {
	lib.Clear()   // want `lib.Clear may be referenced only from lib/..., app/allowed \(//gosloplint:only\), not from app/other`
	store.Clear() // want `lib.Clear may be referenced only from`
	s.Raw()       // want `lib.Store.Raw may be referenced only from app/allowed`
	s.Safe()      // not restricted
	_ = lib.Open()
	w.Unbounded() // want `lib.Writer.Unbounded may be referenced only from app/allowed`
	w.Bounded()   // not restricted
	f := s.Raw    // want `lib.Store.Raw may be referenced only from`
	_ = f
	_ = lib.Limit    // want `lib.Limit may be referenced only from`
	_ = lib.Min      // not restricted
	_ = lib.Max      // want `lib.Max may be referenced only from`
	_ = lib.Registry // want `lib.Registry may be referenced only from`
	var h lib.Handle // want `lib.Handle may be referenced only from`
	_ = h
	_ = lib.Box[int]{}.Take() // want `lib.Box.Take may be referenced only from`
}

// embeds promotes Writer's methods, which resolve to Writer's.
type embeds struct{ lib.Writer }

func promoted(e embeds) {
	e.Unbounded() // want `lib.Writer.Unbounded may be referenced only from`
}

// Fake implements Writer. Declaring the method is not a use, and its
// forward to the wrapped Writer's method of the same name and signature is
// not reported: Fake.Unbounded takes on the restriction instead.
type Fake struct{ inner lib.Writer }

func (f Fake) Unbounded() { f.inner.Unbounded() } // want Unbounded:`only app/allowed`
func (f Fake) Bounded()   { f.inner.Unbounded() } // want `lib.Writer.Unbounded may be referenced only from`

// Counted decorates an embedded Writer, forwarding through the embedded
// field. Anything else its forwarding method references is still judged.
type Counted struct {
	lib.Writer
	n int
}

func (c *Counted) Unbounded() { // want Unbounded:`only app/allowed`
	c.n++
	c.Writer.Unbounded()
	lib.Clear() // want `lib.Clear may be referenced only from`
	c.Writer.Bounded()
}

// unrelated has a method of the same name that calls Unbounded on a value
// that is not its receiver: not a forward.
type unrelated struct{}

func (unrelated) Unbounded() {
	var w lib.Writer
	w.Unbounded() // want `lib.Writer.Unbounded may be referenced only from`
}

// diffSig has the name but not the signature, so it implements nothing.
type diffSig struct{ inner lib.Writer }

func (d diffSig) Unbounded(n int) {
	d.inner.Unbounded() // want `lib.Writer.Unbounded may be referenced only from`
}

// Within the package, the wrapper's own restriction does not apply.
func concrete(f Fake) { f.Unbounded() }

// Root in a signature is reported; in a local it is not.
func Take(r lib.Root) {} // want `lib.Root may appear in a signature only in app/allowed \(//gosloplint:confine\), not in Take's`

func Give() *lib.Root { return nil } // want `lib.Root may appear in a signature only in app/allowed`

func (h holder) Each(fn func([]lib.Root)) {} // want `lib.Root may appear in a signature only in`

type holder struct {
	roots map[string]lib.Root // want `lib.Root may appear in a signature only in app/allowed \(//gosloplint:confine\), not in holder's`
}

type source interface {
	Root() lib.Root // want `lib.Root may appear in a signature only in`
}

type alias = lib.Root // want `lib.Root may appear in a signature only in`

func local() {
	r := lib.NewRoot() // a local holding a Root is fine
	var r2 lib.Root    // so is a declared one
	_, _ = r, r2
}

var _, _, _, _, _ = calls, promoted, concrete, local, Give
var _ source
var _ alias
