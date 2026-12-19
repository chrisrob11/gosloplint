package handover

import (
	"fmt"
	"sort"
	"strings"
)

type issue struct{ space, name, key, reason, kind, id string }

// sortByName and sortByReason compare other fields of two elements: the
// shared function would take a func for each field. Not reported. From
// radar's attention.go.
func sortByName(out []issue) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].space != out[j].space {
			return out[i].space < out[j].space
		}
		if out[i].name != out[j].name {
			return out[i].name < out[j].name
		}
		if out[i].key != out[j].key {
			return out[i].key < out[j].key
		}
		return len(out[i].id)+i < len(out[j].id)+j
	})
}

func sortByReason(out []issue) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].reason != out[j].reason {
			return out[i].reason < out[j].reason
		}
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		if out[i].id != out[j].id {
			return out[i].id < out[j].id
		}
		return len(out[i].id)+i < len(out[j].id)+j
	})
}

func loadUser(string) (int, error) { return 0, nil }
func loadTeam(string) (int, error) { return 0, nil }
func saveUser(int) error           { return nil }
func saveTeam(int) error           { return nil }

// touchUser and touchTeam load and save with two functions each: two steps
// in common order, not one decision. Not reported. From beads' related.go.
func touchUser(id string, seen map[string]bool) error {
	if id = strings.TrimSpace(id); id == "" || seen[id] {
		return fmt.Errorf("bad id %q of %d", id, len(seen))
	}
	n, err := loadUser(id)
	if err != nil {
		return fmt.Errorf("load %s: %w", id, err)
	}
	seen[id] = n > len(seen)*2
	if err := saveUser(n + 1); err != nil {
		return fmt.Errorf("save %s: %w", id, err)
	}
	return nil
}

func touchTeam(id string, seen map[string]bool) error {
	if id = strings.TrimSpace(id); id == "" || seen[id] {
		return fmt.Errorf("bad id %q of %d", id, len(seen))
	}
	n, err := loadTeam(id)
	if err != nil {
		return fmt.Errorf("load %s: %w", id, err)
	}
	seen[id] = n > len(seen)*2
	if err := saveTeam(n + 1); err != nil {
		return fmt.Errorf("save %s: %w", id, err)
	}
	return nil
}

type parserA struct{ pos int }

func (p *parserA) next() int       { return p.pos }
func (p *parserA) labels(int) bool { return false }

type parserB struct{ pos int }

func (p *parserB) next() int       { return p.pos + 1 }
func (p *parserB) labels(int) bool { return true }

// parse is spelled alike on two types whose next and labels are their own:
// the shared function would need an interface of both. Not reported. From
// prometheus' openmetricsparse.go.
func (p *parserA) parse(in string) (int, error) {
	t := p.next()
	if t < 0 || t > len(in)*2 {
		return 0, fmt.Errorf("token %d of %q", t, in)
	}
	for p.labels(t) {
		if t = p.next(); t == 0 {
			return 0, fmt.Errorf("end of %q at %d", in, p.pos)
		}
		p.pos += t + 1
	}
	return t + p.pos*2, nil
}

func (p *parserB) parse(in string) (int, error) {
	t := p.next()
	if t < 0 || t > len(in)*2 {
		return 0, fmt.Errorf("token %d of %q", t, in)
	}
	for p.labels(t) {
		if t = p.next(); t == 0 {
			return 0, fmt.Errorf("end of %q at %d", in, p.pos)
		}
		p.pos += t + 1
	}
	return t + p.pos*2, nil
}

// canonical folds the separators of a name.
func canonical(s string) string {
	if s == "" {
		return ""
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' || c == '-' || c == '_' {
			c = '_'
		}
		if len(out) > 0 && c == '_' && out[len(out)-1] == '_' {
			continue
		}
		out = append(out, c)
	}
	return strings.ToLower(string(out))
}

// canonicalActor is a duplicate of canonical, kept rather than sharing an
// import: storage sits below validation. Keep the two in sync. Not reported:
// its doc says why. From beads' identity.go.
func canonicalActor(s string) string {
	if s == "" {
		return ""
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' || c == '-' || c == '_' {
			c = '_'
		}
		if len(out) > 0 && c == '_' && out[len(out)-1] == '_' {
			continue
		}
		out = append(out, c)
	}
	return strings.ToLower(string(out))
}

// purge and sweep share their second half alone: the first two statements
// of each have no match, so the range starts after them. From beads'
// wisp_proxied_server.go.
func purge(ids []string, dry bool) int {
	limit := len(ids) * 2
	if dry {
		limit = 1
	}
	kept, total := []string{}, 0
	for i, id := range ids {
		if id = strings.TrimSpace(id); id != "" && i < limit {
			kept = append(kept, strings.ToUpper(id))
			total += len(id)
		}
	}
	fmt.Println("kept", len(kept), strings.Join(kept, ", "))
	return total + limit
}

func sweep(ids []string, limit int) int {
	kept, total := []string{}, 0 // want `lines \d+-\d+ duplicate lines \d+-\d+ of apart.go \(purge\): move the shared statements into one function both call$`
	for i, id := range ids {
		if id = strings.TrimSpace(id); id != "" && i < limit {
			kept = append(kept, strings.ToUpper(id))
			total += len(id)
		}
	}
	fmt.Println("kept", len(kept), strings.Join(kept, ", "))
	return total + limit
}
