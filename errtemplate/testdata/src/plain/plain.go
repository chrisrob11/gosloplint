// Package plain is checked with every flag set: a table of plain strings,
// %(name) placeholders, <...> optional segments, a reserved key, the code as
// the second argument, and a field constructor of its own.
package plain

type Field struct{}

func F(key string, v any) Field { return Field{} }

type Messages map[int]string

func (Messages) Errorf(op string, code int, fields ...Field) error { return nil }

var msgs = Messages{
	1: "%(op): %(path) not found< after %(tries)>",
	2: "%(op): denied",
}

func f() []error {
	return []error{
		msgs.Errorf("open", 1, F("path", "/x")),
		msgs.Errorf("open", 1, F("path", "/x"), F("tries", 3)),
		msgs.Errorf("open", 1),               // want `msgs.Errorf passes no field "path"`
		msgs.Errorf("open", 2, F("op", "x")), // want `passes field "op", which its template "%\(op\): denied" has no placeholder for`
	}
}

var _ = f
