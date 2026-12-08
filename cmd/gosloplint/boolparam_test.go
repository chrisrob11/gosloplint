package main

import "testing"

const boolparamSrc = `package bp

type Flag bool

type Opener interface {
	Open(read, write bool) error
}

type file struct{}

func (file) Open(read, write bool) error { return nil }

var _ Opener = file{}

func Copy(dst, src string, force, dry bool) error { return nil }

func render(s string, pretty, color bool) string { return s }

func quiet(s string, pretty, color bool) string { return s }

func named(s string, a, b Flag) string { return s }

func One(s string, ok bool) string { return s }

func use(p, c bool) {
	_ = render("x", true, false)
	_ = render("x", p, c)
	_ = quiet("x", p, c)
	_ = named("x", true, false)
	_ = One("x", true)
}

//gosloplint:ignore exp:boolparam a wire format fixes the order
func Wire(a, b bool) {}
`

func TestBoolparam(t *testing.T) {
	sloppyModule(t, map[string]string{
		"bp/bp.go":      boolparamSrc,
		"bp/bp_test.go": "package bp\n\nimport \"testing\"\n\nfunc TestCopy(t *testing.T) { _ = Copy(\"a\", \"b\", true, true) }\n",
		"other/o.go":    "package other\n\nfunc Both(a, b bool) {}\n",
	})
	bp := []string{
		"bp/bp.go:15:6: Copy takes 2 bool parameters; 1 of its 1 calls pass two or more true/false literals: name the choices with a typed constant or an options struct",
		"bp/bp.go:17:6: render takes 2 bool parameters; 1 of its 2 calls pass",
	}
	sloppyFinds(t, append(bp, "other/o.go:3:6: Both takes 2 bool parameters; 0 of its 0 calls pass"), "-checks", "boolparam", "./...")
	sloppyFinds(t, bp, "-checks", "boolparam", "./bp")
}
