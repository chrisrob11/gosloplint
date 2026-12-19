// Package extract holds long comments above blocks of code: some the lines
// of a function waiting for its name, some tied to the code around them.
package extract

import (
	"errors"
	"sync"
)

type store struct {
	mu   sync.Mutex
	rows map[string]int
}

func (s *store) drop(string) error { return nil }

// Sweep holds a block that makes a function: the receiver, two values in, one
// back and an error.
func (s *store) Sweep(keep map[string]bool, limit int) (int, error) {
	freed := 0
	s.mu.Lock()
	s.mu.Unlock()

	// The slow deletion happens after all retires, outside the lock, so // want `body: comment in a function body is 4 lines, limit 3: a long explanation above a block of code says the block wants a name: move lines 28-39 into a method of \*store taking keep, freed, limit and returning freed, an error, whose name and doc comment carry the why, and cut what narrates the lines, or exempt`
	// hits never wait on it. A crash before it finishes leaves debris for
	// the sweeper, as does a removal failure here: those bytes are not
	// counted freed.
	for name := range s.rows {
		if keep[name] {
			continue
		}
		if err := s.drop(name); err != nil {
			return 0, err
		}
		freed++
		if freed == limit {
			break
		}
	}

	if freed == 0 {
		return 0, errors.New("nothing to sweep")
	}
	return freed, nil
}

// Deferred holds a defer in the block: moved, it would run at the new
// function's end, so nothing is told to move.
func (s *store) Deferred(names []string) int {
	total := 0
	for range names {
		total++
	}

	// The lock is held to the end of the function, as the caller reads the // want `body-why: comment in a function body is 4 lines, limit 3: it sits above lines too few, or too tied to the code around them, to be a function`
	// rows this one counted and a sweep between the two would make the
	// total wrong; taking it later would leave the window open, and the
	// reads below it would then race.
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range names {
		if s.rows[n] > 0 {
			total += s.rows[n]
			s.rows[n] = 0
		}
	}

	return total
}

// Skips holds a continue of the loop around the block, which no function
// could take.
func (s *store) Skips(names []string) int {
	total := 0
	for _, n := range names {
		total++
		// A name with no row is one the sweeper took between the listing // want `body-why: comment in a function body is 4 lines`
		// and this read, so it is skipped and not counted as missing: the
		// caller would report it as lost, and it was not, it was retired
		// on purpose by another run.
		v, ok := s.rows[n]
		if !ok {
			total--
			continue
		}
		if v > 10 {
			total += v
			s.rows[n] = 0
		}
	}
	return total
}

// Returns holds a return of a value from the middle of the function: moved
// into another, it would return there.
func (s *store) Returns(name string) int {
	total := len(name)

	// The first row wins where two names differ by case alone: the older // want `body-why: comment in a function body is 4 lines`
	// client wrote them so and the newer reads either, which is why the
	// loop stops at the first and does not sum them, as it would count
	// one row twice.
	for n, v := range s.rows {
		if len(n) == total {
			total += v
			if v > 3 {
				return v
			}
			total--
		}
	}

	return total
}

// Local holds a type only this function sees.
func Local(rows []int) int {
	type pair struct{ a, b int }
	var out []pair

	// Neighbours are paired so that a gap between two rows shows as a pair // want `body-why: comment in a function body is 4 lines`
	// whose sides differ, which the reader below counts; pairing them in
	// the reader would walk the rows twice, and the rows are the one
	// large thing this function holds.
	for i := range rows {
		if i > 0 {
			p := pair{rows[i-1], rows[i]}
			if p.a != p.b {
				out = append(out, p)
			}
		}
	}

	return len(out)
}

// Closure documents a function literal, which is a function already.
func Closure(rows []int) int {
	_ = rows
	// sum adds the rows from i on, going round to the first again when it // want `body-why: comment in a function body is 4 lines, limit 3: it documents the closure sum, which is already a function: keep what sum does and the constraint it keeps, as a doc comment would, and cut what its body shows`
	// passes the last, so a caller may start at any row and still read
	// each of them once; it never reads a row twice, which the total
	// depends on.
	sum := func(i int) int {
		n := 0
		for j := range rows {
			k := (i + j) % len(rows)
			n += rows[k]
			n++
		}
		return n
	}
	return sum(1)
}
