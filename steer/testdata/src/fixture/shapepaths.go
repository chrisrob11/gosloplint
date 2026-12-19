package fixture

import "encoding/json"

type authority struct {
	window string
	grants []string
	admin  bool
}

// peerGrants answers with more the further it gets: the keys set after an
// early return are missing from what that return handed back, as those of a
// branch are. From tuios' Daemon.peerGrants.
func peerGrants(pid int, pa *authority, asker string) map[string]any { // want `returns-any-shape: peerGrants .* \("type", "pid", "mode", ...\): .* know its fields; "admin", "window" and "grants" are not set on every path, so make each of those fields a pointer with omitempty`
	out := map[string]any{"type": "grants", "pid": pid, "mode": "ask", "host": ""}
	if pa == nil {
		out["pane"] = false
		return out
	}
	out["pane"] = true
	if asker != pa.window {
		out["admin"] = pa.admin
		return out
	}
	out["window"] = pa.window
	out["grants"] = pa.grants
	out["admin"] = pa.admin
	return out
}

// answer sets one key on every path and two on some: naming the one is
// shorter. From tuios' verbconn.go.
func answer(id int, result any, fail string) map[string]any { // want `returns-any-shape: answer .* know its fields; of the keys only "id" is set on every path, so make every other field a pointer with omitempty, or a reader sees a zero value where the key was missing$`
	if fail != "" {
		return map[string]any{"id": id, "error": fail}
	}
	out := map[string]any{"id": id}
	switch r := result.(type) {
	case nil:
		out["empty"] = true
	default:
		out["result"] = r
	}
	return out
}

// moveBody's empty map has none of the keys. From larkcli's dimMoveBody.
func moveBody(from, to int) map[string]any { // want `returns-any-shape: moveBody .*; no key is set on every path, so make every field a pointer`
	if from == to {
		return map[string]any{}
	}
	return map[string]any{"source": from, "destination": to, "dry_run": false}
}

// rowsOf builds two kinds of row: each lacks what the other has.
func rowsOf(ids []string) []map[string]any { // want `returns-any-shape: rowsOf .*\("id", "error", "title"\): .*; "error" and "title" are not set on every path`
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			out = append(out, map[string]any{"id": id, "error": "not found"})
			continue
		}
		out = append(out, map[string]any{"id": id, "title": id})
	}
	return out
}

// retry hands back another function's map on one path: its keys count too.
// From gh-aw's gradeNativeRetry.
func retry(n int) map[string]any { // want `returns-any-shape: retry .*\("message", "value", "unit"\): .*; no key is set on every path, .*; return the same struct from unavailable, whose map is returned here as it is$`
	if n < 0 {
		return unavailable("no calls")
	}
	return map[string]any{"value": n, "unit": "calls"}
}

func unavailable(message string) map[string]any { return map[string]any{"message": message} }

// grade hands back what a table of funcs built, whose keys cannot be read: a
// struct of the one map here would lose them. Not reported. From gh-aw's
// gradeNativeTrajectoryEvidence.
func grade(graders map[string]func(int) (map[string]any, error), id string, n int) (map[string]any, error) {
	if n > 100 {
		return map[string]any{"value": nil, "message": "too large"}, nil
	}
	return graders[id](n)
}

// eventRow hands back a decoded map too. Not reported. From larkcli's
// meetingEventsEventRow.
func eventRow(raw []byte) map[string]any {
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return map[string]any{"row_type": "event"}
	}
	row["row_type"] = "event"
	return row
}

// initialize's map reaches modern, through a func literal and as an any,
// which adds a key to any map it gets and passes by anything else. Not
// reported. From tuios' Server.initialize.
func initialize(version string) map[string]any {
	return map[string]any{"version": version, "name": "tuios"}
}

func modern(method string, result any) any {
	m, ok := result.(map[string]any)
	if !ok {
		return result
	}
	m["resultType"] = method
	return m
}

func handle(method string) any {
	reply := func(result any, err error) any {
		if err == nil {
			result = modern(method, result)
		}
		return result
	}
	if method == "initialize" {
		return reply(initialize("1"), nil)
	}
	return nil
}

// envelope holds its payload as an any, and a switch elsewhere reads it as a
// map. Not reported. From larkcli's mail_watch.go.
type envelope struct{ payload any }

func failurePayload(reason string) map[string]any { return map[string]any{"ok": false, "reason": reason} }

func failed(reason string) envelope { return envelope{payload: failurePayload(reason)} }

func (e envelope) reason() string {
	switch p := e.payload.(type) {
	case map[string]any:
		s, _ := p["reason"].(string)
		return s
	}
	return ""
}

// verbs are called by name, and the one caller reads a map. Not reported.
type verb interface{ Run(id string) any }

type stopVerb struct{}

func (stopVerb) Run(id string) any { return stopped(id) }

func stopped(id string) map[string]any { return map[string]any{"id": id, "stopped": true} }

func runVerb(v verb, id string) bool {
	res := v.Run(id)
	m, ok := res.(map[string]any)
	return ok && m["stopped"] == true
}

// changes' obj is a named result, set from a cache: no parameter to make a
// type parameter of. Not reported. From radar's run.subjectChanges.
func changes(cache func() any, n int) (total int, obj any, err error) {
	if n == 0 {
		return 0, nil, nil
	}
	obj = cache()
	return n, obj, nil
}

// owner's nil says there is none: the struct goes by pointer.
func owner(name string) map[string]any { // want `returns-any-shape: owner .* know its fields; some path returns nil for none, so return a pointer to the struct$`
	if name == "" {
		return nil
	}
	return map[string]any{"name": name, "kind": "user"}
}

// scope's nil goes into an any that is compared with nil: a nil pointer
// there is not nil. Not reported. From larkcli's buildRequestScope.
func scope(all bool) any {
	if !all {
		return nil
	}
	return map[string]any{"allow_all": all, "kind": "scope"}
}

func withScope(body map[string]any, all bool) {
	setScope(body, scope(all))
}

func setScope(body map[string]any, v any) {
	if v != nil {
		body["scope"] = v
	}
}

// agentEntry's map joins a tree that another function made, and whose elements
// tools asserts to maps. Not reported. From gh-aw's connectorAgentAdapter.
func agentEntry(image string) map[string]any {
	return map[string]any{"type": "stdio", "container": image}
}

func section(tree map[string]any, key string) map[string]any {
	s, _ := tree[key].(map[string]any)
	return s
}

func expand(tree map[string]any, images map[string]string) {
	servers := section(tree, "mcp-servers")
	for name, image := range images {
		servers[name] = agentEntry(image)
	}
}

func tools(tree map[string]any) (n int) {
	for _, raw := range section(tree, "mcp-servers") {
		if t, ok := raw.(map[string]any); ok && t["type"] == "stdio" {
			n++
		}
	}
	return n
}

// hint goes into such a tree under a key that nobody asserts.
func hint(next string) map[string]any { // want `returns-any-shape: hint `
	return map[string]any{"next_step": next, "kind": "hint"}
}

func addHint(tree map[string]any) { tree["hint"] = hint("list") }

// meta's caller ranges over it, as it can over no struct. Not reported.
func meta(version string) map[string]any {
	return map[string]any{"version": version, "client": "x"}
}

func lay(over map[string]string, version string) {
	for k, v := range meta(version) {
		over[k], _ = v.(string)
	}
}
