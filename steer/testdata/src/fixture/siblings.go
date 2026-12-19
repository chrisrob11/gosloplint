package fixture

import "fmt"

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

// setChannel marshals what it is given.
func setChannel(out map[string]string, name string, v any) {
	out[name] = fmt.Sprint(v)
}

// A func literal called where it stands is a map literal with conditions:
// it is no API, and the marshaller reads it. From picoclaw's
// ToStandardChannels.
func channels(on bool, token string) map[string]string {
	out := map[string]string{}
	setChannel(out, "dingtalk", func() map[string]any {
		m := map[string]any{"enabled": on}
		if token != "" {
			m["token"] = token
		}
		return m
	}())
	return out
}

// Every caller reads the one key at once. From larkcli's logIDFromHeader.
func logIDFrom(header map[string]string) map[string]any { // want `returns-any-shape: logIDFrom returns map\[string\]any with the one key "log_id", and every caller reads that key at once: return its value itself, not a map$`
	id := header["x-logid"]
	if id == "" {
		return nil
	}
	return map[string]any{"log_id": id}
}

func logID(header map[string]string) string {
	id, _ := logIDFrom(header)["log_id"].(string)
	return id
}

// coverage's map goes into one map beside maps others decode: a struct does
// not fit there. From gh-aw's nativeInvocationCoverage.
func coverage(n, of int) map[string]any {
	return map[string]any{"value": n, "of": of}
}

func grades(n int, others map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{"coverage": coverage(n, 10)}
	for id, v := range others {
		out[id], _ = v.(map[string]any)
	}
	return out
}

// A map put beside others of its own builder is still a struct's.
func spread(n, of int) map[string]any { // want `returns-any-shape: spread returns map\[string\]any built under fixed keys \("value", "of"\)`
	return map[string]any{"value": n, "of": of}
}

func spreads(n int) []map[string]any {
	return []map[string]any{spread(n, 10), spread(n, 100)}
}

// A literal beside the builder's maps spells its keys too: one more field.
// From larkcli's buildTriageMessageMeta.
func triage(id, from string) map[string]any { // want `returns-any-shape: triage returns map\[string\]any built under fixed keys \("id", "from"\)`
	return map[string]any{"id": id, "from": from}
}

func triages(ids []string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, id := range ids {
		if id == "" {
			out[id] = map[string]any{"id": id, "error": "not found"}
			continue
		}
		out[id] = triage(id, "inbox")
	}
	return out
}

// An any beside others holds a struct too. From multica's viewDateCondition.
func dateRange(from, to string) any { // want `returns-any-shape: dateRange returns any built under fixed keys \("from", "to"\)`
	return map[string]any{"from": from, "to": to}
}

func query(q map[string]any, from, to string, running bool) {
	q["running"] = running
	q["date"] = dateRange(from, to)
}

// nullText goes into SQL arguments alone; its test asserts the string, which
// no pointer would spare production code. From beads' NullString.
func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func insertRow(exec func(string, ...any), title string) {
	exec("insert", title, nullText(title))
}
