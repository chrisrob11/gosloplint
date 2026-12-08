package main

import (
	"slices"
	"testing"
)

const orphantodoSrc = `package ot

// TODO: retry on conflict.
func a() {}

// TODO(#12): cache the result.
func b() {}

// FIXME see https://example.com/issues/9 before release.
func c() {}

// XXX(ABC-123) the order is unstable.
func d() {}

// HACK(alice): skip the second pass.
func e() {}

// The result is cached; a TODO mid-sentence is not a note.
func f() {}

/*
TODO handle the empty case,
tracked as #77.
*/
func g() {}

// TODO: split this,
// once the API settles.
// FIXME: and this, see #8.
func h() {}

// TODOS are listed elsewhere.
func i() {}

//gosloplint:ignore exp:orphantodo the note is the reader's warning
// XXX
func j() {}

// TODO(proj/42) migrate.
func k() {}
`

func TestOrphantodo(t *testing.T) {
	sloppyModule(t, map[string]string{
		"ot/ot.go":      orphantodoSrc,
		"ot/ot_test.go": "package ot\n\n// TODO cover the slow path.\nvar _ = 0\n",
	})
	base := []string{
		"ot/ot.go:3:4: TODO with no tracking reference: cite an issue (#123), a URL or a tracker ID",
		"ot/ot.go:15:4: HACK with no tracking reference",
		"ot/ot.go:27:4: TODO with no tracking reference",
		"ot/ot_test.go:3:4: TODO with no tracking reference",
	}
	sloppyFinds(t, append(base, "ot/ot.go:39:4: TODO with no tracking reference"), "-checks", "orphantodo", "./...")
	noID := slices.Concat(base, []string{"ot/ot.go:12:4: XXX with no tracking reference", "ot/ot.go:39:4: TODO with no tracking reference"})
	sloppyFinds(t, noID, "-checks", "orphantodo", "-todo-ref", "", "./...")
	sloppyFinds(t, append(base[:len(base):len(base)], "ot/ot.go:12:4: XXX with no tracking reference"), "-checks", "orphantodo", "-todo-ref", `proj/[0-9]+`, "./...")
}
