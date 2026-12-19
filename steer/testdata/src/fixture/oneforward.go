package fixture

import "errors"

// sandbox's result is returned on as a Shape with its error unread: a nil
// *Circle there would be a Shape that is not nil. Not reported. From artex's
// mcp_sandbox.go.
func sandbox(host string) (Shape, error) {
	if host == "" {
		return nil, errors.New("no sandbox")
	}
	return &Circle{}, nil
}

func localSandbox() (Shape, error) { return sandbox("localhost") }

// squareOf returns a struct: its zero value, not nil, goes beside the error.
func squareOf(side int) (Shape, error) { // want `returns-one-concrete: squareOf .* return Square, with its zero value where it returns nil now\.`
	if side == 0 {
		return nil, errors.New("no square")
	}
	return Square{}, nil
}

// counted wraps the Shape it is given: the outermost layer is no caller's
// business. Not reported. From beads' server.go.
type counted struct {
	Shape
	n int
}

func counting(s Shape) Shape { return &counted{Shape: s} }

// shapeOf is a factory whose other kinds are not written yet. Not reported.
// From gastown's registry.go.
func shapeOf(kind string) (Shape, error) {
	switch kind {
	case "circle":
		return &Circle{}, nil
	case "square":
		return nil, errors.New("square: not yet implemented")
	}
	return nil, errors.New("unknown kind")
}

// PainterConfig is where a caller puts its own Painter. NewPainter's is the
// default one. Not reported. From multica's outbound.go.
type Painter interface{ Paint() }

type PainterConfig struct{ Painter Painter }

type oilPainter struct{}

func (oilPainter) Paint() {}

func NewPainter() Painter { return oilPainter{} }

// union holds two Shapes: a node of a tree, not a layer around one.
type union struct{ a, b Shape }

func (union) Area() int { return 0 }

func join(a, b Shape) Shape { return union{a, b} } // want `returns-one-concrete: join .* return union\.`
