package fixture

import (
	"crypto"
	"crypto/ed25519"
	"encoding/json"
	"example.com/other"
	"strconv"
)

// Any says any in its doc; only its result counts.
func Any() any { return 1 } // want `returns-any: Any returns any, but every value it returns is int: return int, so callers need no type assertion`

func Empty() interface{} { return "x" } // want `returns-any: Empty returns interface\{\}, but every value it returns is string`

// nullID is nil or an int64, as a database argument often is. No caller
// type-asserts it, so a pointer would remove no assertion: not reported.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// nullName's caller type-asserts its result: *string would remove that.
func nullName(name string) any { // want `returns-any-nil: nullName returns any, but every value it returns is nil or string: return \*string, nil for none`
	if name == "" {
		return nil
	}
	return name
}

func greet(name string) string {
	v := nullName(name)
	if s, ok := v.(string); ok {
		return "hello " + s
	}
	return "hello"
}

// Keep hands back what it was given: a type parameter says so.
func Keep(v any) any { return v } // want `returns-any: Keep returns its parameter v unchanged as any: make it generic`

// payload builds a fixed shape: a struct says it.
func payload(id string) map[string]any { // want `returns-any-shape: payload returns map\[string\]any built under fixed keys \("id", "kind"\): define a struct with a field for each key \(json tags where it is encoded as JSON\)`
	return map[string]any{"id": id, "kind": "user"}
}

// body adds a key when it is set: omitempty says that.
func body(name string, limit int) map[string]any { // want `returns-any-shape: body returns map\[string\]any built under fixed keys \("limit", "name"\)`
	out := map[string]any{"limit": limit}
	if name != "" {
		out["name"] = name
	}
	return out
}

// rows is a slice of one shape.
func rows(ids []string) []any { // want `returns-any-shape: rows returns \[\]any built under fixed keys \("id", "type", "on", \.\.\.\)`
	out := []any{}
	for _, id := range ids {
		out = append(out, map[string]any{"id": id, "type": "member", "on": true, "at": 0})
	}
	return out
}

// logArgs is slog's ...any of key-value pairs.
func logArgs(id string, n int) []any { // want `returns-any-pairs: logArgs returns \[\]any of key-value pairs: one misaligned pair logs !BADKEY`
	args := []any{"id", id}
	if n > 0 {
		args = append(args, "n", n)
	}
	return args
}

// copyKeys fills its map under keys known only at run time.
func copyKeys(src map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range src {
		out[k] = v
	}
	return out
}

// decoded is JSON of a shape this function does not know.
func decoded(b []byte) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// child walks a decoded tree: it asserts its parameter, so the value is
// not the caller's own type.
func child(node any, key string) any {
	m, ok := node.(map[string]any)
	if !ok {
		return node
	}
	return m[key]
}

// load returns a call's results whole: the call's any.
func load(b []byte) (map[string]any, error) { return decoded(b[1:]) }

// sqlArgs is []any for database/sql's ...any: no other type spreads there.
func sqlArgs(ids []int64) []any {
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}

// token is one of several types, as json.Decoder.Token's is.
func token(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

// templateData has no named type to return.
func templateData(v string) any { return struct{ V string }{v} }

func nilOnly() any { return nil }

// crypto names its any and fixes it.
func publicKey() crypto.PublicKey { return ed25519.PublicKey(nil) }

// config is marshalled by a yaml package this one never imports.
type config struct{}

func (config) MarshalYAML() (any, error) { return map[string]any{"k": 1}, nil }

// Source's one implementation returns an int: the interface can say so.
type Source interface {
	Next() any // want `returns-any: Source.Next returns any, but every implementation here returns int: return int, so callers need no type assertion`
}

type ints struct{}

func (ints) Next() any { return 1 }

// A callback's result is the callback's own; the funcs it holds are read
// where they are declared.
type hooks struct{ run func() any }

func register(func() any) {}

// The literal is only ever called: its type is its own.
func local() {
	get := func() any { return 1.5 } // want `returns-any: local.func returns any, but every value it returns is float64`
	_ = get()
	put := func() any { return 2 }
	register(put)
}

// doArithmetic backs a template func: its result is an int64, a float64 or
// a string by its inputs, so any is its type. From hugo's tpl/math.
func doArithmetic(inputs []any, op rune) (value any, err error) {
	value = inputs[0]
	for i := 1; i < len(inputs); i++ {
		value, err = other.DoArithmetic(value, inputs[i], op)
		if err != nil {
			return
		}
	}
	return
}
