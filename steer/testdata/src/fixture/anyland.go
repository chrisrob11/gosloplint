package fixture

import (
	"context"
	"database/sql"
	"strings"
)

// setOpt keeps an option only when it is set.
func setOpt(p map[string]any, key string, v any) {
	if v != nil {
		p[key] = v
	}
}

// envPane's result goes to setOpt, which tests it against nil: a nil
// *string there would set the option. Not reported, though another caller
// guards it and one stores it in a map.
func envPane(getenv func(string) string) any {
	if v := getenv("PANE_ID"); strings.TrimSpace(v) != "" {
		return v
	}
	return nil
}

func paneSplit(getenv func(string) string) map[string]any {
	p := map[string]any{"focus": false}
	setOpt(p, "target_pane_id", envPane(getenv))
	if pane := envPane(getenv); pane != nil {
		p["pane_id"] = pane
	}
	return p
}

// nilOr's result is compared with values decoded from JSON: a *float64
// never equals a float64. Not reported.
func nilOr(n int) any {
	if n == 0 {
		return nil
	}
	return float64(n)
}

func usageMatches(start map[string]any, read int) bool {
	return start["cache_read_input_tokens"] == nilOr(read)
}

// selectorStrings' closure's results are returned as a diff row's any
// values, whose readers test them against nil. Not reported.
func selectorStrings(oldSel, newSel *string) (any, any) {
	render := func(sel *string) any {
		if sel == nil {
			return nil
		}
		return strings.ToUpper(*sel)
	}
	return render(oldSel), render(newSel)
}

// ftsFilter's nil comes only with false: the value type is the fix, its
// zero value beside false, not a pointer.
func ftsFilter(term string) (cond string, arg any, ok bool) { // want `returns-any: ftsFilter returns any, but every value it returns is string, and nil only beside false: return string, its zero value beside false, so callers need no type assertion`
	if len(term) < 3 {
		return "", nil, false
	}
	return "rowid IN (SELECT rowid FROM fts WHERE fts MATCH ?)", `"` + term + `"`, true
}

type schemaContract struct{ name string }

// ShortcutSchema keeps its unexported contract out of the package's API
// on purpose: callers could not name its type. Not reported.
func ShortcutSchema(c *schemaContract) (any, bool) {
	if c == nil {
		return nil, false
	}
	return *c, true
}

// NullInt hands database/sql what i points to, or nil: database/sql
// reads a nil *int as NULL already.
func NullInt(i *int) any { // want `returns-any-nil: NullInt returns any, nil or what its parameter i points to: database/sql reads a nil pointer as NULL and encoding/json writes null, so pass the pointer itself where NullInt is called and delete NullInt`
	if i == nil {
		return nil
	}
	return *i
}

// issueArgs is a query's arguments: an element of a []any is read as a
// collection, so it leaves NullInt reported.
func issueArgs(title string, minutes *int) []any {
	return []any{title, NullInt(minutes)}
}

// firstAudit's untyped nil is SQL NULL, where a nil []byte is up to the
// driver. Not reported.
func firstAudit(audits [][]byte) any {
	if len(audits) == 0 {
		return nil
	}
	return audits[0]
}

func insertAudit(ctx context.Context, db *sql.DB, audits [][]byte) error {
	_, err := db.ExecContext(ctx, "INSERT INTO audit (raw) VALUES (?)", firstAudit(audits))
	return err
}

type wtServer struct{}

type relayServer struct{ wt *wtServer }

// WebTransportServer returns the server's WebTransport state as an opaque
// value: modules that import the library may type-assert it to its type.
// Not reported.
func (s *relayServer) WebTransportServer() any {
	if s.wt == nil {
		return nil
	}
	return s.wt
}

// issueParams feeds a request's Params, a map[string]any: the API
// dictates the map. Not reported.
type apiRequest struct{ Params map[string]any }

func issueParams(appID string) map[string]any {
	return map[string]any{"app_id": strings.TrimSpace(appID)}
}

func newIssueRequest(appID string) apiRequest { return apiRequest{Params: issueParams(appID)} }

// dragResult is returned whole by a handler of the action registry's
// signature, (map[string]any, error). Not reported.
func dragResult(x, y int) (map[string]any, error) {
	return map[string]any{"dragged": true, "dragX": x, "dragY": y}, nil
}

var actions = map[string]func(x, y int) (map[string]any, error){"drag": dragHandler}

func dragHandler(x, y int) (map[string]any, error) { return dragResult(x, y) }

// proxyPolicy builds a Kubernetes object by hand: the typed struct of its
// kind is the fix, converted for applyPolicy's map.
func applyPolicy(obj map[string]any) error { return nil }

func applyProxy(name string) error { return applyPolicy(proxyPolicy(name)) }

func proxyPolicy(name string) map[string]any { // want `returns-any-shape: proxyPolicy returns map\[string\]any built as a Kubernetes NetworkPolicy object under fixed keys \("apiVersion", "kind", "metadata", \.\.\.\): build it as k8s.io/api's typed NetworkPolicy \(networkingv1.NetworkPolicy for a NetworkPolicy, corev1.Pod for a Pod\), so the compiler checks its fields`
	return map[string]any{
		"apiVersion": "networking.k8s.io/v1",
		"kind":       "NetworkPolicy",
		"metadata":   map[string]any{"name": name},
		"spec":       map[string]any{},
	}
}
