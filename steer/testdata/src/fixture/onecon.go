package fixture

import (
	"bytes"
	"errors"
	"io"
)

type remoteOptions struct{ Body []byte }

// BodyReader returns nil for no body: a *bytes.Buffer result would hand
// http.NewRequest a typed nil io.Reader, so it is not reported.
func (o remoteOptions) BodyReader() io.Reader {
	if o.Body == nil {
		return nil
	}
	return bytes.NewBuffer(o.Body)
}

// lookup's nil, false is none, not a failure: not reported.
func lookup(ok bool) (Shape, bool) {
	if !ok {
		return nil, false
	}
	return &Circle{}, true
}

// loadShape returns nil only beside an error: a caller never uses the result
// then, so the one concrete type is reported.
func loadShape(fail bool) (Shape, error) { // want `returns-one-concrete: loadShape returns the interface Shape, but every return statement returns \*Circle: return \*Circle, and test the error before passing the result on as Shape, since a nil \*Circle in it is not nil\.`
	if fail {
		return nil, errors.New("fail")
	}
	return &Circle{}, nil
}

// Wide is a storage interface; wideStub has most of its methods and is
// used through a narrower one, so its methods' signatures are Wide's.
type Wide interface {
	Items() Shape
	Count() int
	Close() error
}

type wideStub struct{}

func (wideStub) Items() Shape { return &Circle{} }
func (wideStub) Count() int   { return 0 }

// model's Update returns a helper closure's results: its signature is
// Update's, which an interface fixes.
type model struct{ s Shape }

func (m *model) Update(msg int) (Shape, int) {
	handle := func(msg int) (Shape, int) {
		return &Circle{}, msg
	}
	if msg > 0 {
		return handle(msg)
	}
	return m.s, 0
}
