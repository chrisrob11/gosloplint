package gitlog

import (
	"slices"
	"testing"
)

func TestCoChange(t *testing.T) {
	g := BuildCoChange([][]string{
		{"a", "b", "c"},
		{"a", "b"},
		{"a"},
		{"b", "c"},
	})
	if g.Changes["a"] != 3 || g.Changes["b"] != 3 || g.Changes["c"] != 2 {
		t.Errorf("Changes = %v, want a 3, b 3, c 2", g.Changes)
	}
	if g.Edges["a"]["b"] != 2 || g.Edges["b"]["a"] != 2 || g.Edges["a"]["c"] != 1 || g.Edges["b"]["c"] != 2 {
		t.Errorf("Edges = %v", g.Edges)
	}
	if got := g.Confidence("c", "b"); got != 1 {
		t.Errorf("Confidence(c, b) = %v, want 1", got)
	}
	if got := g.Confidence("a", "b"); got != 2.0/3 {
		t.Errorf("Confidence(a, b) = %v, want 2/3", got)
	}
	if got := g.Confidence("z", "a"); got != 0 {
		t.Errorf("Confidence(z, a) = %v, want 0", got)
	}
	want := []Pair{{"a", "b", 2}, {"a", "c", 1}, {"b", "c", 2}}
	if got := g.Pairs(); !slices.Equal(got, want) {
		t.Errorf("Pairs = %v, want %v", got, want)
	}

	g.Prune(2)
	want = []Pair{{"a", "b", 2}, {"b", "c", 2}}
	if got := g.Pairs(); !slices.Equal(got, want) {
		t.Errorf("Pairs after Prune(2) = %v, want %v", got, want)
	}
	g.Prune(3)
	if len(g.Edges) != 0 {
		t.Errorf("Edges after Prune(3) = %v, want none, the items left with no edge dropped", g.Edges)
	}
}
