// Package lib declares the restricted symbols.
package lib

// Clear may be called only from lib's own subtree and app/allowed.
//
//gosloplint:only lib/... app/allowed
func Clear() {} // want Clear:`only lib/... app/allowed`

// Open is not restricted.
func Open() *Store { return &Store{} }

// Store has one restricted method.
type Store struct{}

// Raw is restricted.
//
//gosloplint:only app/allowed
func (*Store) Raw() {} // want Raw:`only app/allowed`

// Safe is not.
func (*Store) Safe() {}

// Writer has one restricted method.
type Writer interface {
	// Unbounded is restricted, on every implementation called through Writer.
	//
	//gosloplint:only app/allowed
	Unbounded() // want Unbounded:`only app/allowed`
	Bounded()
}

// Limit is a restricted constant.
//
//gosloplint:only app/allowed
const Limit = 10 // want Limit:`only app/allowed`

// Registry is a restricted variable.
//
//gosloplint:only app/allowed
var Registry = map[string]int{} // want Registry:`only app/allowed`

// Handle is a restricted type.
//
//gosloplint:only app/allowed
type Handle struct{} // want Handle:`only app/allowed`

// Root may appear in signatures only in app/allowed.
//
//gosloplint:confine app/allowed
type Root struct{} // want Root:`confine app/allowed`

// NewRoot is not restricted, so anyone may hold a Root in a local.
func NewRoot() Root { return Root{} }

// Box is generic, with a restricted method.
type Box[T any] struct{ v T }

// Take is restricted.
//
//gosloplint:only app/allowed
func (b Box[T]) Take() T { return b.v } // want Take:`only app/allowed`

// Use inside the declaring package is always allowed.
func use(w Writer) {
	Clear()
	(&Store{}).Raw()
	w.Unbounded()
	_ = Limit
	_ = Registry
	_ = Handle{}
}

var _ = use

// Grouped declarations carry their directive on the spec.
const (
	// Max is restricted.
	//
	//gosloplint:only app/allowed
	Max = 1 // want Max:`only app/allowed`
	// Min is not.
	Min = 0
)
