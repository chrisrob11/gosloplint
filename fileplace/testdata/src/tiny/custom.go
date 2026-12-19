package tiny

// custom.go adds a method to a generated type. From prometheus: folded into
// point.pb.go, the next run of the generator would delete it.
func (p Point) Twice() int { return p.X * 2 }
