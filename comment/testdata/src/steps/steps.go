// Package steps holds runs of comments that narrate each step of a
// function, and comments that do not.
package steps

import "errors"

// Sync narrates each step: every comment says what the next line does.
func Sync(src, dst []int) int {
	// Create the buffer // want `narrates: 4 comments in a row narrate each step \("Create the buffer // want .*", ...\): the code already says what each step does; delete them, keep a comment only where it says`
	buf := make([]int, 0, len(src))
	// Copy the source rows
	buf = append(buf, src...)
	// Write them to the destination
	n := copy(dst, buf)
	// Return the count
	return n
}

// Numbered narrates its steps by number, inside a loop body: the run is
// the loop's, reported once.
func Numbered(rows [][]int) int {
	total := 0
	for _, r := range rows {
		// Step 1: take the length // want `narrates: 3 comments in a row`
		n := len(r)
		// Step 2: add it up
		total += n
		// Step 3: clear the row
		clear(r)
	}
	return total
}

// Why has a comment on each step, but each says why: kept.
func Why(m map[string]int, k string) (int, error) {
	// Check the cache first so a hit never takes the lock.
	v, ok := m[k]
	// Return early, since a miss is the common case here.
	if !ok {
		return 0, errors.New("miss")
	}
	// Set it again to refresh the entry before the sweeper runs.
	m[k] = v
	return v, nil
}

// Listed numbers its steps 1., 2., 3.
func Listed(src []int) int {
	// 1. take the length // want `narrates: 3 comments in a row`
	n := len(src)
	// 2. double it
	n *= 2
	// 3. hand it back
	return n
}

// Two has two step comments in a row: too few to be a pattern.
func Two(src []int) int {
	// Create the buffer
	buf := append([]int(nil), src...)
	// Return its length
	return len(buf)
}

// Labels has one-word section labels, not narration.
func Labels() int {
	// Setup
	x := 1
	// Act
	y := x + 1
	// Assert
	return y
}

// Broken has a run cut by a comment that is not a step: no run of three.
func Broken(src []int) int {
	// Create the buffer
	buf := append([]int(nil), src...)
	// Copy the rows
	n := len(buf)
	// The sweeper may have run; n is a snapshot.
	n++
	// Return the count
	return n
}

// Spaced has step comments set apart from their lines by a blank line:
// headings over paragraphs, not narration of the next line.
func Spaced(src []int) int {
	// Create the buffer

	buf := append([]int(nil), src...)
	// Copy the rows

	n := len(buf)
	// Return the count

	return n
}
