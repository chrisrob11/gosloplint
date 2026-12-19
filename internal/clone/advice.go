package clone

import (
	"cmp"
	"fmt"
	"go/types"
	"slices"
	"strings"
)

// notes are what each caller needs back from p's function: how it goes on,
// and the variables the run sets. With rest set the function takes what
// follows the run in each copy as a func, which reads those variables.
func (p *plan) notes(rest bool) []string {
	var out []string
	if n := len(p.returns); n > 0 {
		at, back := "return at line "+p.returns[0], "a bool each caller checks"
		if n > 1 {
			at = "returns at lines " + list(p.returns)
		}
		if p.given {
			back = "what is returned there too, and " + back
		}
		out = append(out, "the "+at+" must still end each caller, so return "+back)
	}
	if n := len(p.jumps); n > 0 {
		what := p.jumps[0].Tok.String()
		at := what + " at line " + p.jumpLines[0]
		if n > 1 {
			at = what + "s at lines " + list(p.jumpLines)
		}
		out = append(out, "the "+at+" must stay in each caller, so return a bool that says when to")
	}
	plain, carried, pinned, shared := names(p.results), names(p.carried), names(p.pinned), names(p.shared)
	switch {
	case rest:
		all := slices.Concat(p.results, p.carried, p.pinned, p.shared)
		if slices.SortStableFunc(all, inOrder); len(all) > 0 {
			out = append(out, "pass "+list(names(all))+" to that func, which reads what these lines set")
		}
	case len(plain) > 0:
		out = append(out, "return "+list(plain)+", which later statements of the caller read")
	}
	if !rest && len(carried) > 0 {
		it, its := "it", "its old value"
		if len(carried) > 1 {
			it, its = "them", "their old values"
		}
		out = append(out, "pass "+list(carried)+" in and return "+it+", as these lines read "+its+", or keep "+it+" on some path")
	}
	if n := len(p.stops); n > 0 && !rest {
		at := "line " + p.stops[0]
		if n > 1 {
			at = "lines " + list(p.stops)
		}
		out = append(out, "the error returned at "+at+" ends each caller, and "+p.errVar+" does not: return the two as two results")
	}
	if !rest && len(pinned) > 0 {
		out = append(out, "return a pointer to "+list(pinned)+", which later statements of the caller read: its type must not be copied once used")
	}
	if !rest && len(shared) > 0 {
		out = append(out, "return "+list(shared)+" too, by pointer if the function literal here that uses it can still run after these lines")
	}
	if !rest && len(p.declared) > 0 {
		out = append(out, "declare "+list(names(p.declared))+" in each caller, whose later statements set it")
	}
	pointers := names(p.pointers)
	if len(p.sets) > 0 {
		// Of two types, so no one pointer: its fields are set apart.
		pointers = slices.DeleteFunc(pointers, func(v string) bool {
			return slices.ContainsFunc(p.sets, func(f string) bool { return strings.HasPrefix(f, v+".") })
		})
	}
	if len(pointers) > 0 {
		out = append(out, "pass a pointer to "+list(pointers)+", which these lines change in place")
	}
	return out
}

// inOrder orders variables as declared, and errors last.
func inOrder(a, b *types.Var) int { return cmp.Or(errorLast(a, b), cmp.Compare(a.Pos(), b.Pos())) }

func names(vars []*types.Var) []string {
	var out []string
	for _, v := range vars {
		out = append(out, v.Name())
	}
	return out
}

// maxPlaces is how many differences a message spells out.
const maxPlaces = 4

// drift is the note naming what the copies differ in, and how a function
// takes each: "" for nothing.
func (p *plan) drift() string {
	var at, as []string
	for _, pl := range slices.SortedStableFunc(slices.Values(p.places), func(a, b place) int { return cmp.Compare(a.line, b.line) }) {
		if !p.whole && p.nilTest != "" && lastName(p.nilTest) == pl.here {
			continue // only asked whether it is nil
		}
		if pl.kind != typ || p.whole || len(p.reads)+len(p.sets)+len(p.common) > 0 {
			at = append(at, fmt.Sprintf("line %d (%s)", pl.line, pl.said()))
		}
	}
	more := len(at) - maxPlaces
	if more > 0 {
		at = append(at[:maxPlaces], fmt.Sprintf("%d more places", more))
	}
	if p.words > 0 && len(at) > 0 {
		more := "another string"
		if p.words > 1 {
			more = fmt.Sprintf("%d more strings", p.words)
		}
		at[len(at)-1] += " (" + more + " the same way)"
	}
	has := func(kind int) bool {
		return slices.ContainsFunc(p.places, func(pl place) bool { return pl.kind == kind })
	}
	if has(call) {
		i := slices.IndexFunc(p.places, func(pl place) bool { return pl.kind == call })
		as = append(as, "a call as a func"+p.places[i].returning())
	}
	if has(accessor) {
		as = append(as, "a field of a value these lines make, or a value built from one, as a func")
	}
	if has(field) {
		as = append(as, "a field these lines set by pointer")
	}
	if has(locked) {
		as = append(as, "a value that must not be copied by pointer")
	}
	if p.whole && has(typ) {
		as = append(as, "a type as a type parameter")
	}
	var out []string
	if len(at) > 0 {
		note := "the copies differ at " + list(at)
		if p.whole || slices.ContainsFunc(p.places, func(pl place) bool { return pl.kind != typ }) {
			note += ": take each as a parameter"
		}
		if len(as) > 0 {
			note += " (" + strings.Join(as, "; ") + ")"
		}
		out = append(out, note)
	}
	if len(p.with) > 0 {
		out = append(out, "move "+list(p.with)+" with them, which both packages declare alike")
	}
	if len(p.common) > 0 {
		out = append(out, "take "+list(p.common)+", of a type both copies hold, as no type parameter can use its fields")
	}
	fields := p.reads
	if p.embeds() {
		all := slices.Clone(p.sets)
		for _, f := range fields {
			if !slices.Contains(all, f) {
				all = append(all, f)
			}
		}
		return strings.Join(append(out, "move "+list(all)+" into a struct that both types embed, and make the function its method: it sets fields of two types"), "; ")
	}
	switch {
	case p.asStruct() && len(p.locks) > 0:
		out = append(out, "take pointers to "+list(fields)+" as one struct that each caller fills, as they are fields of two types, "+p.lockNote())
	case len(p.locks) > 0 && len(fields) > 0 && p.viaFunc():
		out = append(out, "no type parameter can read "+list(fields)+", so pass a func that returns a pointer to each, "+p.lockNote())
	case len(p.locks) > 0 && len(fields) > 0:
		out = append(out, "pass pointers to "+list(fields)+", as no type parameter can read a field, "+p.lockNote())
	case p.asStruct():
		out = append(out, "take "+list(fields)+" as one struct that each caller fills, as they are fields of two types")
	case len(fields) == 0:
	case p.viaFunc():
		out = append(out, "no type parameter can read "+list(fields)+", so pass a func that returns it, or share only the lines after it is read and pass its value")
	default:
		out = append(out, "pass the values of "+list(fields)+", as no type parameter can read a field")
	}
	if len(p.sets) > 0 {
		out = append(out, "set "+list(p.sets)+" in each caller, from a value the function returns")
	}
	if p.nilTest != "" {
		out = append(out, p.nilNote())
	}
	return strings.Join(out, "; ")
}

// lockNote says why a function takes pointers to the fields beside p's locks.
func (p *plan) lockNote() string {
	return "never the values: " + list(p.locks) + " must not be copied, and what a lock guards must be read while it is held"
}

// nilNote says how the function tests nilTest, of two types, for nil.
func (p *plan) nilNote() string {
	if p.whole && p.nilPointer {
		return "take " + p.nilTest + " as a pointer to the type parameter (*T), not as a T or an interface, so that its nil test still works"
	}
	return "test " + p.nilTest + " for nil in each caller and pass the answer, reading its fields only where it is not nil"
}

// returning is what the func passed for a call needs when the copies call
// two functions of different results.
func (p place) returning() string {
	if p.generic {
		return ", generic over its result"
	}
	return ""
}

// size is how much of a comparison differs.
func (c *comparison) size() int {
	return len(c.places) + len(c.reads) + len(c.sets) + len(c.common)
}

// list joins names.
func list(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return names[0]
}
