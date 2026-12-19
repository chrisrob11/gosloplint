package clone_test

import (
	"go/token"
	"strings"
	"testing"

	"github.com/chrisrob11/gosloplint/internal/clone"
)

// TestMessageNamesWhatAMoveWouldChange copies one run into two functions.
// The message says what each caller needs back, or keeps, when the run is
// moved into a function of its own, and nothing when the move is plain.
func TestMessageNamesWhatAMoveWouldChange(t *testing.T) {
	const work = "x := f(s.a, 1) + f(s.b, 2)\ny := f(x, 3) + f(x, 4)\nif x > y { x = f(y, 5) }\n"
	for _, tc := range []struct {
		name, body string // @ is a statement whose shape the copies differ in
		want       []string
		not        string
	}{
		{"all of a function", work + "return f(x, y)", nil, ";"},
		{"a value read later", work + "@\ng(x)\nreturn 0", []string{"; return x, which later"}, ""},
		{"a value written before it is read", work + "@\nx = 2\ng(x)\nreturn 0", nil, "; return"},
		{"a parameter set and read later", work + "n = f(x, y)\n@\ng(n)\nreturn 0", []string{"; return n, which later"}, ""},
		{"a named result and a naked return", work + "out = f(x, y)\n@\nreturn", []string{"; return out, which later"}, ""},
		{"an early return of a constant", work + "if y > 3 { return 0 }\n@\nreturn 1", []string{"the return at line ", "return a bool each caller checks"}, ""},
		{"an early return", work + "if y > 3 { return x }\n@\nreturn 1", []string{"the return at line ", "return what is returned there too, and a bool each caller checks"}, ""},
		{"an early return in a literal", work + "g(func() int { return 2 })\n@\nreturn 1", nil, "the return at"},
		{"a continue", "for range n {\n" + work + "if y > 3 { continue }\n@\n}\nreturn 1", []string{"the continue at line ", "must stay in each caller"}, ""},
		{"a break of a loop inside", "for range n {\n" + work + "for { break }\n@\n}\nreturn 1", nil, "must stay"},
		{"a break of a labelled loop outside", "out: for range n {\n" + work + "for { break out }\n@\n}\nreturn 1", []string{"the break at line "}, ""},
		{"a break in a switch inside", "for range n {\n" + work + "switch { case y > 3: if x > 1 { break }; g(2) }\n@\n}\nreturn 1", nil, "must stay"},
		{"a recover", "defer func() {\nif r := recover(); r != nil {\n" + work + "g(r, x)\n}\n@\n}()\nreturn 1", []string{"call recover (line ", "returns nil in a function that one calls"}, ""},
		{"a variable of the function around a literal", "g(func() {\n" + work + "n = f(x, y)\n})\n@\nreturn 1", nil, "; return"},
		{"a variable set in a literal that goes on", "g(func() {\n" + work + "n = f(x, y)\n@\n})\nreturn 1", []string{"; return n, which later"}, "x"},
		{"a deferred close in a block that returns", work + "if y > 2 { defer g(x); return f(x, y) }\n@\nreturn 1", nil, "in each copy"},
		{"a defer before a plain return", work + "defer g(x)\nreturn 1", nil, "in each copy"},
		{"a defer in a clause", work + "switch { case n > 2: defer g(x) }\n@\nreturn 1", []string{"and leave `defer g(x)` (line "}, ""},
	} {
		fset := token.NewFileSet()
		d := clone.NewDetector(fset, clone.Config{MinNodes: 35})
		src := "package p\n\nfunc (s *st) a(n int) (out int) {\n" + strings.ReplaceAll(tc.body, "@", "g(1)") + "\n}\n" +
			"\nfunc (s *st) b(n int) (out int) {\n" + strings.ReplaceAll(tc.body, "@", "g(1 + 2)") + "\n}\n"
		add(t, fset, d, "a.go", src)
		got := d.Clones()
		if len(got) == 0 {
			t.Errorf("%s: no clone", tc.name)
			continue
		}
		msg := got[0].Message("a.go", "")
		for _, w := range tc.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%s: Message = %q, want %q in it", tc.name, msg, w)
			}
		}
		if _, fix, _ := strings.Cut(msg, "both call"); tc.not != "" && strings.Contains(fix, tc.not) {
			t.Errorf("%s: Message = %q, want no %q", tc.name, msg, tc.not)
		}
	}
}

// TestMessageNamesWhereTheCopiesDiffer: merging two copies picks one of
// each value they differ in, so the message names each. A function's own names are its arguments, unless one copy swaps
// them.
func TestMessageNamesWhereTheCopiesDiffer(t *testing.T) {
	const run = "x := f(p, 1) + f(q, 2)\ny := f(x, 3) + f(q, 4)\nif x > y { x = f(p, 5) }\nz := f(x, y) + f(y, x)\nfor z > x { z -= f(x, y) }\nreturn f(z, y)\n"
	for _, tc := range []struct {
		name, b, want string
	}{
		{"renamed alone", strings.NewReplacer("p", "r", "x", "w").Replace(run), ""},
		{"a literal", strings.Replace(run, "3", "30", 1), "differ at line 14 (`30` here, `3` there): take each as a parameter"},
		{"two literals", strings.NewReplacer("3", "30", "5", "50").Replace(run), "differ at line 14 (`30` here, `3` there) and line 15 (`50` here, `5` there): take each as a parameter"},
		{"three literals", strings.NewReplacer("3", "30", "4", "40", "5", "50").Replace(run), "line 14 (`30` here, `3` there), line 14 (`40` here, `4` there) and line 15 (`50` here, `5` there):"},
		{"swapped arguments", strings.Replace(run, "f(p, 5)", "f(q, 5)", 1), "differ at line 15 (`q` here, `p` there):"},
	} {
		fset := token.NewFileSet()
		d := clone.NewDetector(fset, clone.Config{MinNodes: 30})
		add(t, fset, d, "a.go", "package p\n\nfunc a(p, q int) int {\n"+run+"}\n\nfunc b(p, q, r int) int {\n"+tc.b+"}\n")
		got := d.Clones()
		if len(got) != 1 {
			t.Errorf("%s: clones = %+v, want one", tc.name, got)
			continue
		}
		if msg := got[0].Message("a.go", ""); !strings.Contains(msg, tc.want) || tc.want == "" && strings.Contains(msg, "differ") {
			t.Errorf("%s: Message = %q, want %q", tc.name, msg, tc.want)
		}
	}
}

// TestATestHelperCleansUp: a defer in setup two tests share would run when
// the helper returns, so the helper registers it with t.Cleanup.
func TestATestHelperCleansUp(t *testing.T) {
	const setup = "\ts := open(t, 1)\n\tdefer func() { s.sync(); s.flush(); s.close(); remove(t, 2) }()\n\ts.start(t)\n"
	fset := token.NewFileSet()
	d := clone.NewDetector(fset, clone.Config{MinNodes: 34, Tests: true})
	add(t, fset, d, "a_test.go", "package p\n\nfunc TestA(t *testing.T) {\n"+setup+"\tfor s.next() {\n\t}\n}\n\nfunc TestB(t *testing.T) {\n"+setup+"\ts.end = 1\n}\n")
	got := d.Clones()
	if len(got) != 1 {
		t.Fatalf("clones = %+v, want one", got)
	}
	want := "registers the defer (line 13) with t.Cleanup instead: a defer runs when the helper returns, before the rest of the test; return s,"
	if msg := got[0].Message("a_test.go", got[0].Check(false)); !strings.Contains(msg, want) {
		t.Errorf("Message = %q, want %q", msg, want)
	}
}
