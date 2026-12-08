package gitlog

import "sort"

// CoChange counts how often items, such as packages, change together.
type CoChange struct {
	// Changes is how many change sets hold each item.
	Changes map[string]int
	// Edges is, for items a and b, how many change sets hold both; it is
	// symmetric, Edges[a][b] == Edges[b][a].
	Edges map[string]map[string]int
}

// Pair is two items, A before B, and how many change sets hold both.
type Pair struct {
	A, B    string
	Support int
}

// BuildCoChange counts sets, each the distinct items of one change set.
func BuildCoChange(sets [][]string) *CoChange {
	g := &CoChange{Changes: map[string]int{}, Edges: map[string]map[string]int{}}
	for _, items := range sets {
		for i, a := range items {
			g.Changes[a]++
			for _, b := range items[i+1:] {
				g.addEdge(a, b)
			}
		}
	}
	return g
}

// addEdge counts one more change set holding both a and b.
func (g *CoChange) addEdge(a, b string) {
	if g.Edges[a] == nil {
		g.Edges[a] = map[string]int{}
	}
	if g.Edges[b] == nil {
		g.Edges[b] = map[string]int{}
	}
	g.Edges[a][b]++
	g.Edges[b][a]++
}

// Prune drops the edges held by fewer than minCount change sets, and the
// items left with no edge.
func (g *CoChange) Prune(minCount int) {
	for item, neighbors := range g.Edges {
		for n, count := range neighbors {
			if count < minCount {
				delete(neighbors, n)
			}
		}
		if len(neighbors) == 0 {
			delete(g.Edges, item)
		}
	}
}

// Confidence is the share of the change sets holding a that also hold b,
// P(b | a); 0 when no set holds a.
func (g *CoChange) Confidence(a, b string) float64 {
	if g.Changes[a] == 0 {
		return 0
	}
	return float64(g.Edges[a][b]) / float64(g.Changes[a])
}

// Pairs is each edge once, its items in order, sorted by A then B.
func (g *CoChange) Pairs() []Pair {
	var out []Pair
	for a, neighbors := range g.Edges {
		for b, count := range neighbors {
			if a < b {
				out = append(out, Pair{A: a, B: b, Support: count})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].A != out[j].A {
			return out[i].A < out[j].A
		}
		return out[i].B < out[j].B
	})
	return out
}
