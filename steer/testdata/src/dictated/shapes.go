package dictated

import "strings"

// Not reported: the map is encoded as TOML, where json tags mean nothing
// and a struct's field names become the keys.

type tomlFormat int

const TOML tomlFormat = 1

func encodeConfig(v any, format tomlFormat, b *strings.Builder) { _, _ = v, format; b.WriteString("x") }

func securityMap(policies map[string]any) map[string]any {
	return map[string]any{"security": policies}
}

func toTOML(policies map[string]any) string {
	sec := securityMap(policies)
	var b strings.Builder
	encodeConfig(sec, TOML, &b)
	return b.String()
}

// Not reported: a synthetic node fed back into a walker of generic maps.

func mergeNode(props map[string]any) (map[string]any, bool) {
	return map[string]any{"type": "object", "properties": props}, true
}

func walk(node map[string]any) int { return len(node) }

func walkMerged(props map[string]any) int {
	merged, ok := mergeNode(props)
	if !ok {
		return 0
	}
	return walk(merged)
}

var _, _ = toTOML, walkMerged
