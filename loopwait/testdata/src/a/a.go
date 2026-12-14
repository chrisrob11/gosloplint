package a

type Future struct{}

func (Future) Get() ([]byte, error) { return nil, nil }
func (Future) MustGet() []byte      { return nil }

type Range struct{}

func (Range) GetSliceWithError() ([][]byte, error) { return nil, nil }

type Tx struct{}

func (Tx) Get(k string) Future     { return Future{} }
func (Tx) GetRange(r string) Range { return Range{} }

type store struct{ tr Tx }

func inRange(tr Tx, ks []string) {
	for _, k := range ks {
		_, _ = tr.Get(k).Get() // want `tr.Get\(k\).Get\(\) creates a future and waits on it in the same loop iteration`
	}
}

func inFor(s store) {
	for i := 0; i < 3; i++ {
		_ = s.tr.Get("k").MustGet() // want `s.tr.Get\("k"\).MustGet\(\) creates a future`
	}
}

// A hit in a nested loop is reported once, not once per loop.
func nested(tr Tx, ks, js []string) {
	for _, k := range ks {
		for _, j := range js {
			_, _ = tr.Get(k + j).Get() // want `creates a future and waits on it`
		}
	}
}

func loadOne(tr Tx, k string) []byte {
	d, _ := tr.Get(k).Get()
	return d
}

func (s store) fetch(k string) []byte { return s.tr.Get(k).MustGet() }

func helpers(s store, ks []string) {
	for _, k := range ks {
		_ = loadOne(s.tr, k) // want `loadOne waits on a future it creates, and is called here once per loop iteration`
		_ = s.fetch(k)       // want `fetch waits on a future it creates`
	}
}

// The shapes below must not be reported.

func outsideLoop(tr Tx, k string) { _, _ = tr.Get(k).Get() }

func pipelined(tr Tx, ks []string) [][]byte {
	futures := make([]Future, len(ks))
	for i, k := range ks {
		futures[i] = tr.Get(k)
	}
	out := make([][]byte, len(ks))
	for i, f := range futures {
		out[i] = f.MustGet()
	}
	return out
}

func batch(tr Tx) {
	for {
		_, _ = tr.GetRange("r").GetSliceWithError()
		break
	}
}

func helperOutsideLoop(tr Tx, k string) { _ = loadOne(tr, k) }

// loopsInside waits inside its own loop, which is reported there, so a call
// to it in a loop is not reported again.
func loopsInside(tr Tx, ks []string) {
	for _, k := range ks {
		_ = tr.Get(k).MustGet() // want `creates a future`
	}
}

func callsLoopsInside(tr Tx, kss [][]string) {
	for _, ks := range kss {
		loopsInside(tr, ks)
	}
}

func closures(tr Tx, ks []string) {
	for _, k := range ks {
		go func() { _ = tr.Get(k).MustGet() }()
		defer func() { _ = loadOne(tr, k) }()
	}
}

// A Get taking no key is not a read.
type cache struct{}

func (cache) Get() cache      { return cache{} }
func (cache) MustGet() []byte { return nil }

func noKey(c cache, n int) {
	for range n {
		_ = c.Get().MustGet()
	}
}

// A function value named like a method is not a method.
type fns struct{ Get func(string) Future }

func funcField(f fns, ks []string) {
	for _, k := range ks {
		_ = f.Get(k).MustGet() // the wait is a method, the create is not
	}
}

var _ = []any{inRange, inFor, nested, helpers, outsideLoop, pipelined, batch, helperOutsideLoop, callsLoopsInside, closures, noKey, funcField}
