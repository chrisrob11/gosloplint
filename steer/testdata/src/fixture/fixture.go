// Package fixture plants every form the interface checks report, and the
// forms they must leave alone.
package fixture

import (
	"io"
	"iter"
	"sort"

	"example.com/other"
)

// Shape is a package interface with two implementations.
type Shape interface{ Area() int }

// Square is one Shape.
type Square struct{}

// Area implements Shape.
func (Square) Area() int { return 1 }

// Circle is the other.
type Circle struct{}

// Area implements Shape.
func (*Circle) Area() int { return 2 }

// Pick is a factory of two concrete types, as image.Decode is: the
// interface is the only type both fit.
func Pick(b bool) Shape {
	if b {
		return Square{}
	}
	return &Circle{}
}

func Always() Shape { // want `returns-one-concrete: Always returns the interface Shape, but every return statement returns \*Circle: return \*Circle\.`
	return &Circle{}
}

// A slice of an interface is what a caller holding []Shape needs: []*Circle
// does not convert to it.
func Shapes() []Shape { return []Shape{&Circle{}} }

func Grid() [][2]Shape { return nil }

// The standard library's interfaces are its currency: io.Reader is not
// reported, even when one unexported type is all it hides (a body
// reader, a Transport's http.RoundTripper).
func IOReader() io.Reader { return nil }

type rd struct{}

func (rd) Read([]byte) (int, error) { return 0, nil }

func stdOne() io.Reader { return rd{} }

// StdOne is exported and hides its unexported type behind another
// package's interface, as hash/crc32.New does.
func StdOne() io.Reader { return rd{} }

// A sealed interface is a sum type: only its package implements it.
func OtherSealed() other.Sealed { return nil }

func SI() sort.Interface { return nil }

func Literal() interface{ Area() int } { return nil }

func Err() error { return nil }

func Concrete() *Circle { return &Circle{} }

func Other() other.Node { return other.NewLeaf() } // want `returns-one-concrete: Other .* return \*other.Leaf\.`

func OtherAlias() other.Alias { return nil }

func OtherDefined() other.Defined { return nil }

func OtherErr() other.Err { return nil }

func OtherList() other.Shapes { return nil }

// A func type's result is fixed by the functions it holds, each read where
// it is declared.
type Holder struct {
	Make func() Shape
}

// Maker is a named func type.
type Maker func() Shape

// Factory's methods return an interface, as an interface's must.
type Factory interface {
	Build() Shape
}

func Callback(fn func() Shape) { _ = fn }

func Closure() {
	_ = func() Shape { return Square{} } // want `returns-one-concrete: Closure.func .* return Square\.`
}

func Curried() func() Shape { return nil }

var vA, vB = func() Shape { return Square{} }, func() Shape { return &Circle{} } // want `returns-one-concrete: vA.func .* return Square\.` `returns-one-concrete: vB.func .* return \*Circle\.`

func Ch() chan Shape { return nil }

func PtrI() *Shape { return nil }

func Seq() iter.Seq[Shape] { return nil }

func SeqInt() iter.Seq[int] { return nil }

func Generic[T Shape]() T {
	var t T
	return t
}

// Box is generic over its element.
type Box[T any] struct{ v T }

// Value returns the element.
func (b Box[T]) Value() T { return b.v }

func NilOnly() Shape { return nil }

func Mixed() (Shape, error) { return Square{}, nil } // want `returns-one-concrete: Mixed .* return Square\.`

func Conv() Shape { return Square(Square{}) } // want `returns-one-concrete: Conv .* return Square\.`

func FromNew() Shape { return new(Circle) } // want `returns-one-concrete: FromNew .* return \*Circle\.`

func ViaCall() Shape { return makeSquare() } // want `returns-one-concrete: ViaCall .* return Square\.`

func makeSquare() Square { return Square{} }

func ViaVar() Shape { // want `returns-one-concrete: ViaVar .* return \*Circle\.`
	c := &Circle{}
	return c
}

// Passed returns what it was given: a pass-through, as a getter or a
// registry lookup is.
func Passed(s Shape) Shape { return s }

func Bare() (s Shape) {
	s = Square{}
	return
}

func Both() (Shape, Shape) { return Square{}, Square{} }

func Tuple() (Shape, error) { return pair() }

func pair() (*Circle, error) { return nil, nil }

// Job is what the package's own Scheduler takes: NewJob adapts a func to
// that API, as http.HandlerFunc does. Not reported.
type Job interface{ Do() }

type job struct{ do func() }

func (j job) Do() { j.do() }

func NewJob(do func()) Job { return job{do: do} }

type Scheduler interface{ Schedule(j Job) }

// Logger is returned by NewLogger and NewDefaultLogger both, in a package
// other modules import: its importers hold the interface. Not reported.
type Logger interface{ Info(msg string) }

type logger struct{}

func (logger) Info(string) {}

func NewLogger() Logger { return logger{} }

func NewDefaultLogger() Logger {
	l := NewLogger()
	l.Info("ready")
	return l
}

// Store has one implementation, so its constructor should return it.
type Store interface{ Get() int }

type memStore struct{}

func (*memStore) Get() int { return 0 }

func NewStore() Store { return &memStore{} } // want `sole-implementation: NewStore returns the interface Store, which only \*memStore implements in this package: export the unexported memStore as Store in place of the interface Store and return \*Store, writing \*Store where code names Store, and declare the interface`

func NewShape() Shape { return Square{} } // want `returns-one-concrete: NewShape .* return Square\.`

// unexportedShape hides an unexported type behind Shape, which has other
// implementations: returning the unexported type from an exported function
// would be worse.
type unexportedShape struct{}

func (unexportedShape) Area() int { return 3 }

func NewUnexported() Shape { return unexportedShape{} }

// Handler and HandlerFunc are http.Handler's shape: Wrap adapts a func.
type Handler interface{ Serve() }

// HandlerFunc adapts a func to Handler.
type HandlerFunc func()

// Serve calls f.
func (f HandlerFunc) Serve() { f() }

func Wrap(next Handler) Handler { return HandlerFunc(func() { next.Serve() }) }

// CodedError is an error with more to say: returned as error is.
type CodedError interface {
	error
	Code() int
}

type codedErr struct{}

func (*codedErr) Error() string { return "" }
func (*codedErr) Code() int     { return 1 }

func NewCoded() CodedError { return &codedErr{} }

// conn is a package interface whose one implementation is all it hides.
type conn interface { // want `returns-interface: interface conn has one implementation in this package, \*tcpConn, so its methods returning interfaces \(Peer\) hide one type: return \*tcpConn`
	Peer() Shape
}

type tcpConn struct{}

func (*tcpConn) Peer() Shape { return Square{} }

// dialer has a fake in fixture_test.go: a seam for tests.
type dialer interface {
	Dial() Shape
}

type netDialer struct{}

func (netDialer) Dial() Shape { return Square{} }

// Walk recurses, but no recursion package names fixture.
func Walk(n int) int {
	if n == 0 {
		return 0
	}
	return Walk(n - 1)
}
