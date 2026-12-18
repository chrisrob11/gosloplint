package fixture

import (
	"context"
	"database/sql"
)

// change is a diff entry whose consumers test OldValue == nil and assert
// .(string): a *string there would be a non-nil any.
type change struct {
	Path     string
	OldValue any
	NewValue any
}

type diff struct{ changes []change }

func (d *diff) add(path string, oldV any) {
	d.changes = append(d.changes, change{Path: path, OldValue: oldV})
}

// optionalString's every result lands in an any parameter: the untyped
// nil is the point, so it is not reported.
func optionalString(v string, present bool) any {
	if !present {
		return nil
	}
	return v
}

// optionalNumber's result is stored in an any field.
func optionalNumber(n *int64) any {
	if n == nil {
		return nil
	}
	return *n
}

func record(d *diff, v string, ok bool, n *int64) {
	d.add("spec.queue", optionalString(v, ok))
	d.changes = append(d.changes, change{Path: "n", OldValue: optionalNumber(n)})
}

// nullIfEmpty goes to database/sql, which reads a nil *string as NULL:
// the pointer is the better type.
func nullIfEmpty(s string) any { // want `returns-any-nil: nullIfEmpty returns any, but every value it returns is nil or string: return \*string, nil for none, so callers need no type assertion; database/sql and encoding/json read a nil pointer as NULL and null`
	if s == "" {
		return nil
	}
	return s
}

func insert(ctx context.Context, db *sql.DB, name string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO t (name) VALUES (?)", nullIfEmpty(name))
	return err
}

// nullCount has one caller that tests its local against nil: reported.
func nullCount(n int) any { // want `returns-any-nil: nullCount returns any`
	if n == 0 {
		return nil
	}
	return n
}

func count(d *diff, n int) {
	if v := nullCount(n); v != nil {
		d.add("count", v)
	}
}

// hidden's results land in an any through locals, a tuple assignment and
// a tuple return: not reported.
func hidden(oldOK, newOK bool) (any, any) {
	switch {
	case oldOK && newOK:
		return "(hidden)", "(hidden)"
	case newOK:
		return nil, "(set)"
	}
	return nil, nil
}

func diffHidden(d *diff, c *change, oldOK, newOK bool) (any, any) {
	oldV, newV := hidden(oldOK, newOK)
	d.add("a", oldV)
	d.add("b", newV)
	c.OldValue, c.NewValue = hidden(oldOK, newOK)
	return hidden(oldOK, newOK)
}
