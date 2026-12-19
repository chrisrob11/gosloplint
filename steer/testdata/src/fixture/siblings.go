package fixture

// Three builders named for one another answer in one interface, for one
// variable of their caller: changing one alone breaks the pattern.

type builder struct{ n int }

func (b *builder) createRoundShape(n int) Shape { return &Circle{} }

func (b *builder) createFlatShape(n int, wide bool) Shape { return Square{} }

// makeShape is of two words, so no family shows in its name.
func (b *builder) makeShape() Shape { return Square{} } // want `returns-one-concrete: builder.makeShape returns the interface Shape`

// Every key not set on every path is named, not the first alone.
func triageMeta(msg map[string]string) map[string]any { // want `returns-any-shape: triageMeta returns map\[string\]any built under fixed keys \("id", "subject", "date", ...\): .* know its fields; "date" and "from" are not set on every path, so make each of those fields a pointer with omitempty, or a reader sees a zero value where the key was missing$`
	item := map[string]any{"id": msg["id"], "subject": msg["subject"]}
	if d := msg["date"]; d != "" {
		item["date"] = d
	}
	if f, ok := msg["head_from"]; ok {
		item["from"] = f
	}
	return item
}

// Nor are the keys of the first map returned the only ones.
func formatOf(kind, name string, strict *bool) map[string]any { // want `returns-any-shape: formatOf returns map\[string\]any built under fixed keys \("type", "name", "strict"\): .*; "strict" and "name" are not set on every path`
	if kind != "json_schema" {
		return map[string]any{"type": "json_object"}
	}
	out := map[string]any{"type": "json_schema", "name": name}
	if strict != nil {
		out["strict"] = *strict
	}
	return out
}
