package fixture

type input struct{ x, y, z int }

func check(int) error { return nil }

type calc struct{}

func (c *calc) first(in input) (int, error) {
	a := in.x + in.y*2
	if a > 10 {
		return a, nil
	}
	b := in.z + a
	for i := 0; i < b; i++ {
		a += i
	}
	if err := check(a); err != nil {
		return 0, err
	}
	b += a * 3
	return a + b + in.x, nil
}

// second renames every local and the parameter, and changes two limits: one
// function taking the limits would serve both.
func second(p input) (int, error) {
	total := p.x + p.y*2 // want `lines 28-40 duplicate lines 10-22 of a.go \(calc.first\)`
	if total > 99 {
		return total, nil
	}
	rest := p.z + total
	for k := 0; k < rest; k++ {
		total += k
	}
	if failure := check(total); failure != nil {
		return 0, failure
	}
	rest += total * 11
	return total + rest + p.x, nil
}

// third reads other fields too, six differences in thirteen lines: the
// function would take as many arguments as it has statements, so it is not
// reported.
func third(p input) (int, error) {
	total := p.y + p.z*5
	if total > 7 {
		return total, nil
	}
	rest := p.x + total
	for k := 1; k < rest; k++ {
		total += k
	}
	if failure := check(total); failure != nil {
		return 0, failure
	}
	rest += total * 13
	return total + rest + p.z, nil
}
