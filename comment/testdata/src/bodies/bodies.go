// Package bodies holds long comments in function bodies: above code a
// function could take, and above code there is nothing to extract from.
package bodies

type claimer struct{}
type editor struct{}
type releaser struct{}

// FiresHooks has a why on each case of a type switch: there is nothing to
// extract into a function, so the long comments are not reported.
func FiresHooks(role any) bool {
	switch role.(type) {
	case *claimer:
		return true
	// The editor fires the update hook once per distinct source row it
	// edits, so one batch runs the script several times: the same value
	// to refuse, for the same reason, and the one that multiplies
	// fastest.
	case *editor:
		return true
	case *releaser:
		// The releaser fires the update hook for every release it lands,
		// so a reaper draining abandoned claims would otherwise run the
		// script once per row it freed. It is refused like the others,
		// and the reason is the same.
		return true
	}
	return false
}

// Finish has a design why above its single return: nothing to extract.
func Finish(rows []int) []int {
	kept := rows[:0]
	// The filter and the order run here rather than in the reads above,
	// so both backends narrow and order through one function; a filter
	// pushed into one side's query would put the narrowing in SQL on one
	// backend and in Go on the other.
	return finish(kept)
}

func finish(rows []int) []int { return rows }

// Lookup has a long why above a guard that holds one statement.
func Lookup(m map[string]int, k string) int {
	v, ok := m[k]
	// Anything on file at all, not just anything painted: a round bound
	// to a run whose opening frame is still in flight has no bubble yet,
	// and returning here would leave it on the open list. Retiring the
	// round instead makes the late paint a no-op.
	if !ok {
		return 0
	}

	return v
}

// End has a long comment closing a block, above no statement.
func End() {
	_ = 1
	// Nothing follows: the caller drains the queue itself, and a second
	// drain here would race it. The queue is closed by the caller once
	// it has drained, never here, so there is nothing to do.
	// One more line.
}

// Remove has a long why above a loop and the return after it: the loop
// alone is too little for a function.
func Remove(paths []string) (int, error) {
	freed := 0
	// The slow deletion happens after all retires, outside the lock, so // want `body-why: comment in a function body is 4 lines, limit 3: it sits above lines too few, or too tied to the code around them, to be a function: trim it to their why`
	// hits never wait on it. A crash before it finishes leaves debris for
	// the sweeper, as does a removal failure here: those bytes are not
	// counted freed.
	for _, p := range paths {
		if p == "" {
			continue
		}
		freed++
	}
	return freed, nil
}

// Pick has a long why above one statement that holds a loop of its own: the
// loop is three lines, which a call would not say better.
func Pick(picks []string, at map[string]bool) []string {
	if len(picks) > 0 {
		// An account is served what its list offers it, less what it was // want `body-why: comment in a function body is 4 lines, limit 3: it sits above one statement, where there is nothing to extract`
		// refused: a pick its list does not have is left out; with none
		// left, as if none were picked. It comes back when the list has
		// it again.
		for i, p := range picks {
			if !at[p] {
				picks[i] = ""
			}
		}
	}
	return picks
}
