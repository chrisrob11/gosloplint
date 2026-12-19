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

	// The slow deletion happens after all retires, outside the lock, so // want `body: comment in a function body is 4 lines, limit 3: a long explanation above a block of code says the block wants a name: move lines 28-39 into a method of \*store taking keep, freed, limit and returning freed, an error, and return here when that error is not nil, whose name and doc comment carry the why; or, where the block reads well in place, trim the comment to its why, and cut what narrates the lines, or exempt`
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

type settings struct {
	warmAt, coolAt   string
	warmAts, coolAts []string
	at               int
}

func clocks(ats []string) []string { return ats }

// Normal is settings as they are kept. From magpie's settings: the receiver
// is a copy, so the lines that change it go into a pointer's method, or the
// times they clean would be lost.
func (s settings) Normal() settings {
	if s.at == 0 {
		s.at = 360
	}
	if s.warmAt == "off" {
		s.warmAt = ""
	}
	if s.coolAt == "off" {
		s.coolAt = ""
	}
	// the times of day: the one an older version kept, when the list // want `body: .* move lines 162-174 into a method of \*settings, and call it here \(a pointer's method: the lines change s, and a method of settings would change a copy\), whose name`
	// isn't there (an empty one sent on purpose stays empty), each as
	// 06:00 whichever way it came, earliest first, once; and the first
	// kept as the one for that older version
	for _, w := range []struct {
		at  *string
		ats *[]string
	}{{&s.warmAt, &s.warmAts}, {&s.coolAt, &s.coolAts}} {
		if *w.ats == nil && *w.at != "" {
			*w.ats = []string{*w.at}
		}
		*w.ats = clocks(*w.ats)
		*w.at = ""
		if len(*w.ats) > 0 {
			*w.at = (*w.ats)[0]
		}
	}
	// the check-in's time of day
	s.at++
	return s
}

type tracker struct{ byKey map[string]*settings }

func (tr *tracker) external(id string) bool             { return id != "" }
func (tr *tracker) matchKey(id string) string           { return id }
func (tr *tracker) lookup(id string) (*settings, error) { return tr.byKey[id], nil }

// Resolve looks a row up. From beads' tracker engine: the comment explains
// the first if, whose returns are not an error's alone, so the lookup after
// it is not moved with it.
func (tr *tracker) Resolve(id string) (*settings, error) {
	if row := tr.byKey[id]; row != nil {
		return row, nil
	}
	// Tracker refs come in URL variants (with and without the title // want `body-why: comment in a function body is 4 lines, limit 3: it sits above one statement, where there is nothing to extract: trim it to the why of that statement`
	// slug); match on the same key the index above was built with, which
	// the tracker qualifies, as the ids repeat across projects, and the
	// plain one is tried above.
	if tr.external(id) {
		if key := tr.matchKey(id); key != "" {
			if row := tr.byKey[key]; row != nil {
				return row, nil
			}
		}
	}
	if len(id) > 8 {
		row, err := tr.lookup(id)
		if err != nil {
			return nil, nil
		}
		return row, err
	}
	return nil, nil
}

// Whole ends in the lines the comment is about, so a function they move into
// returns what this one does, every result of it.
func (tr *tracker) Whole(id string) (*settings, error) {
	if id == "" {
		return nil, errors.New("no id")
	}
	if len(id) > 64 {
		return nil, errors.New("long id")
	}
	if !tr.external(id) {
		return nil, errors.New("not external")
	}
	// A lookup by the key the tracker made, then by the id: the row may // want `body: .* move lines \d+-\d+ into a method of \*tracker taking id and returning what this one does \(\*settings, error\), and return its call here, whose name`
	// have been kept under either, as the key was added later, and a row
	// found by neither is one the caller has not imported, which is no
	// error to the caller.
	key := tr.matchKey(id)
	if row := tr.byKey[key]; row != nil {
		return row, nil
	}
	row, err := tr.lookup(id)
	if err != nil {
		return nil, err
	}
	return row, nil
}

type frame struct{ kind, app, tenant, observed string }

func legacy(kind string) frame  { return frame{kind: kind} }
func restore(f frame) frame     { return f }
func onWire(f frame) frame      { return f }
func diverged(a, b frame) error { return nil }

// Compares holds a comment above a setup. From larkcli: it explains the
// comparison past the blank line, so the setup is not what wants its name.
func Compares(kind string) error {
	if kind == "" {
		return nil
	}

	// Compare against what a current bus puts on the wire, its observed // want `body-why: comment in a function body is 4 lines, limit 3: it names what the lines past the blank line do too, so a function of those under it alone may not be what it describes: trim it to the why, the constraint or invariant the lines keep, and cut what narrates them; if it is about the further lines alone, move it above them`
	// clock and tenant included, not against another such frame with two
	// fields filled in, which would agree trivially on the one field the
	// two formats cannot agree on.
	old := legacy(kind)
	old.kind = kind
	restored := restore(old)
	if restored.kind == "" {
		return errors.New("no kind")
	}

	current := legacy(kind)
	current.tenant = "t"
	current.observed = "2023-11-14"
	return diverged(restored, onWire(current))
}

// CompareOne is the same with one word of the comment past the blank line,
// and two values of the setup read there.
func CompareOne(kind string) error {
	if kind == "" {
		return nil
	}

	// Compare against what a current bus actually puts on the wire, not // want `body-why: comment in a function body is 4 lines, limit 3: it names what the lines past the blank line do too, so a function of those under it alone may not be what it describes: trim`
	// against another legacy frame with two fields filled in, which would
	// agree trivially on the one field the two formats cannot agree on, the
	// clock of its observation.
	payload := kind + "payload"
	old := legacy(payload)
	old.kind = kind
	restored := restore(old)
	if restored.kind == "" {
		return errors.New("no kind")
	}

	current := legacy(payload)
	current.tenant = "t"
	return diverged(restored, onWire(current))
}

// rowsFirstMax is the most rows read first.
const rowsFirstMax = 100

// Count holds a comparison of two plans above the line that picks one. From
// beads: the constant's doc is the place for why it is 100.
func (s *store) Count(limit int, first bool) int {
	n := len(s.rows)
	s.mu.Lock()
	s.mu.Unlock()

	// A bounded read goes rows-first, up to a ceiling, because the two // want `body-why: comment in a function body is 9 lines, .*; why rowsFirstMax has its value goes to rowsFirstMax's doc comment, and the measurements behind it to a doc page that links`
	// forms scale differently. Rows-first costs about 0.3 ms per row it
	// reads, whatever the store's size; the other form costs the same at
	// any bound, and that cost grows with the tables.
	// So the crossover moves with the store: it sat near 100 rows on a
	// store of 1k, near 200 at 5k, and past 1,500 at 46k. A page of 51
	// won or tied at every size measured.
	// The ceiling is one batch, which keeps the first three pages of a
	// listing rows-first.
	if first && limit <= rowsFirstMax {
		return limit
	}
	return n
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
