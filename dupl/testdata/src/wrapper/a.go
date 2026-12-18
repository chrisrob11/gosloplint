package fixture

import (
	"log"
	"strings"
)

type data struct{ engine, pip, npm, mods []string }

type pipDep struct{ name, version string }

type npmDep struct{ name, version string }

// collect is the shared generic helper: each typed wrapper below is one
// call to it, with the steps that differ as function literals.
func collect[T any](list []*data, extract func(*data) []string, parse func(string) T, key func(T) string) []T {
	seen := map[string]bool{}
	var out []T
	for _, d := range list {
		for _, s := range extract(d) {
			v := parse(s)
			if k := key(v); !seen[k] {
				seen[k] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// collectPip and collectNpm are thin typed wrappers of collect: the copy
// is already shared, so the two are not reported.
func collectPip(list []*data) []pipDep {
	log.Print("collecting pip dependencies")
	deps := collect(list, func(d *data) []string {
		return append(append([]string{}, d.engine...), d.pip...)
	}, func(s string) pipDep {
		name, version, _ := strings.Cut(s, "==")
		return pipDep{name: name, version: version}
	}, func(p pipDep) string {
		return p.name
	})
	log.Printf("collected %d pip dependencies", len(deps))
	return deps
}

func collectNpm(list []*data) []npmDep {
	log.Print("collecting npm dependencies")
	deps := collect(list, func(d *data) []string {
		return append(append([]string{}, d.engine...), d.npm...)
	}, func(s string) npmDep {
		name, version, _ := strings.Cut(s, "@")
		return npmDep{name: name, version: version}
	}, func(p npmDep) string {
		return p.name
	})
	log.Printf("collected %d npm dependencies", len(deps))
	return deps
}
