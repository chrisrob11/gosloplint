package fixture

import (
	"errors"
	"strings"
)

// MyErr is a pointer error.
type MyErr struct{}

func (*MyErr) Error() string { return "my" }

// check sets e only when bad: when it is not, the caller's err != nil is
// still true.
func check(bad bool) error {
	var e *MyErr
	if bad {
		e = &MyErr{}
	}
	return e // want `typed-nil: check returns e as error, but e is a pointer \(\*MyErr\) declared with no value: on a path that leaves it nil, the caller's != nil check is true`
}

func never() error {
	var e *MyErr
	return e // want `typed-nil: never returns e as error`
}

// Errs is a slice error: nil, it is still a non-nil error.
type Errs []error

func (Errs) Error() string { return "errs" }

func collect(in []error) error {
	var out Errs
	for _, err := range in {
		if err != nil {
			out = append(out, err)
		}
	}
	return out // want `typed-nil: collect returns out as error, but out is a slice \(Errs\)`
}

// A pointer into any is the same trap.
func find(names []string) any { // want `returns-any: find returns any, but every value it returns is \*strings.Builder`
	var b *strings.Builder
	for _, n := range names {
		if n == "x" {
			b = &strings.Builder{}
		}
	}
	return b // want `typed-nil: find returns b as any`
}

// A slice into any is left alone: callers type-assert it, they do not
// compare it with nil.
func words(s string) any { // want `returns-any: words returns any, but every value it returns is \[\]string`
	var out []string
	if s != "" {
		out = strings.Fields(s)
	}
	return out
}

// errors.As sets e through its address.
func as(err error) error {
	var e *MyErr
	if errors.As(err, &e) {
		return e
	}
	return nil
}

func guarded(bad bool) error {
	var e *MyErr
	if bad {
		e = &MyErr{}
	}
	if e != nil {
		return e
	}
	return nil
}

func bothBranches(bad bool) error {
	var e *MyErr
	if bad {
		e = &MyErr{}
	} else {
		e = new(MyErr)
	}
	return e
}

func nilChecked(bad bool) error {
	var e *MyErr
	if bad {
		e = &MyErr{}
	}
	if e == nil {
		return nil
	}
	return e
}

func filled(bad bool) error {
	var e *MyErr
	if e == nil {
		e = &MyErr{}
	}
	return e
}

func loop(tries []bool) error {
	var e *MyErr
	for {
		e = &MyErr{}
		if len(tries) > 0 {
			break
		}
	}
	return e
}

func switched(kind string) error {
	var e *MyErr
	switch kind {
	case "a":
		e = &MyErr{}
	default:
		return nil
	}
	return e
}

// guardedCase returns e only under a case that tests it against nil.
func guardedCase(ok bool) error {
	var e *MyErr
	if ok {
		e = &MyErr{}
	}
	switch {
	case e != nil:
		return e
	default:
		return nil
	}
}

// VectorStore is implemented by vectorMap, whose Complement returns its
// shadowing typed nil from inside a loop: reported.
type VectorStore interface {
	Complement(ss ...any) VectorStore
	Len() int
}

type vectorMap struct{ sets []int }

func (s *vectorMap) Len() int { return len(s.sets) }

// Complement returns nil, or a typed nil when s is among ss.
func (s *vectorMap) Complement(ss ...any) VectorStore {
	if len(ss) == 0 {
		return nil
	}
	for _, v := range ss {
		if v == s {
			var s *vectorMap
			return s // want `typed-nil: vectorMap.Complement returns s as VectorStore`
		}
	}
	return &vectorMap{}
}

// concrete returns *MyErr: the caller holds a pointer and sees nil as nil.
func concrete() *MyErr {
	var e *MyErr
	return e
}
