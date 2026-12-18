// Package api returns slices and maps of interfaces, which are never
// reported: a []*cli.StringFlag does not convert to the []cli.Flag a
// caller passes on, so the interface's container is the type callers need.
package api

import "example.com/cli"

// Shape is this package's own interface.
type Shape interface{ Area() int }

type square struct{}

func (square) Area() int { return 1 }

type circle struct{}

func (circle) Area() int { return 2 }

// Mixed holds two concrete flag types.
func Mixed(def string) []cli.Flag {
	return []cli.Flag{&cli.StringFlag{Name: def}, &cli.BoolFlag{Name: "dry-run"}}
}

// ToLocal holds one concrete type.
func ToLocal() []cli.Flag { return []cli.Flag{&cli.StringFlag{}} }

// Indexed builds a map by index.
func Indexed() map[string]cli.Flag {
	m := map[string]cli.Flag{}
	m["a"] = &cli.StringFlag{}
	return m
}

// Local holds this package's own interface.
func Local() []Shape { return []Shape{square{}} }

// Single returns a lone cli.Flag of two types: a factory.
func Single(b bool) cli.Flag {
	if b {
		return &cli.StringFlag{}
	}
	return &cli.BoolFlag{}
}

// SingleOne returns one exported concrete type behind a third-party
// interface: return it.
func SingleOne() cli.Flag { return &cli.StringFlag{} } // want `returns-one-concrete: SingleOne .* return \*cli.StringFlag\.`
