package a

import "testing"

type tc struct {
	in, want int
}

func TestInline(t *testing.T) {
	for _, c := range []tc{{1, 2}} { // want `this loop ranges over a table of one case`
		_ = c
	}
}

func TestLocal(t *testing.T) {
	cases := []tc{{in: 1, want: 2}}
	for _, c := range cases { // want `this loop ranges over a table of one case`
		t.Run("x", func(t *testing.T) { _ = c })
	}
}

func TestVar(t *testing.T) {
	var cases = []tc{{1, 2}}
	for range cases { // want `table of one case`
	}
}

func TestTwo(t *testing.T) {
	for _, c := range []tc{{1, 2}, {3, 4}} {
		_ = c
	}
}

func TestLocalUsedTwice(t *testing.T) {
	cases := []tc{{1, 2}}
	for _, c := range cases {
		_ = c
	}
	_ = len(cases)
}

func TestLocalAppended(t *testing.T) {
	cases := []tc{{1, 2}}
	cases = append(cases, tc{3, 4})
	for _, c := range cases {
		_ = c
	}
}

func TestMapAndArray(t *testing.T) {
	for range map[string]int{"a": 1} {
	}
	for range [1]int{1} {
	}
}

func TestEmpty(t *testing.T) {
	for range []tc{} {
	}
}

func helper() {
	for range []tc{{1, 2}} {
	}
}
