// Package lessons matches events by path.
package lessons

import "strings"

// Lookup is the value at path, "from.preset", in data.
func Lookup(path string, data map[string]any) any {
	var cur any = data
	for key := range strings.SplitSeq(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[key]
	}
	return cur
}

// Switched is Lookup by a type switch.
func Switched(path []string, cur any) any {
	for i := 0; i < len(path); i++ {
		switch m := cur.(type) {
		case map[string]any:
			cur = m[path[i]]
		default:
			return nil
		}
	}
	return cur
}

// Fixed takes known steps only, so it is no walk by path.
func Fixed(cur any) any {
	for range 2 {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m["next"]
	}
	return cur
}
