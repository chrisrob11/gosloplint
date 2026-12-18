package fixture

type tx struct{ n int }

func check(int) error { return nil }

func withTx(f func(*tx) error) error { return f(&tx{}) }

// first and second each hand their work to withTx, but the literals they
// pass are blocks, and copies of each other: not thin wrappers, so the
// copy is reported.
func first(in int) error {
	return withTx(func(t *tx) error {
		a := in + t.n*2
		if a > 10 {
			return nil
		}
		b := t.n + a
		for i := 0; i < b; i++ {
			a += i
		}
		if err := check(a); err != nil {
			return err
		}
		t.n = a + b*3
		t.n -= in
		return nil
	})
}

func second(in int) error {
	return withTx(func(t *tx) error { // want `lines 32-47 duplicate lines 13-28 of a.go \(first\): move the shared statements into one function both call`
		a := in + t.n*2
		if a > 10 {
			return nil
		}
		b := t.n + a
		for i := 0; i < b; i++ {
			a += i
		}
		if err := check(a); err != nil {
			return err
		}
		t.n = a + b*3
		t.n -= in
		return nil
	})
}
