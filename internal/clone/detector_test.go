package clone_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/chrisrob11/gosloplint/internal/clone"
)

const body = `
	a := in.x + in.y*2
	if a > 10 {
		return a
	}
	b := in.z + a
	for i := 0; i < b; i++ {
		a += i
	}
	b += a * 3
	return a + b
}
`

// add gives d the file src, type-checked on its own: what it names but does
// not declare has no type.
func add(t *testing.T, fset *token.FileSet, d *clone.Detector, name, src string) {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Error: func(error) {}}
	if _, err := conf.Check("example.com/p", fset, []*ast.File{f}, info); err != nil {
		t.Logf("%s: %v", name, err)
	}
	d.Add(f, "example.com/p", info)
}

func TestClonesAcrossFilesNameGenericReceivers(t *testing.T) {
	fset := token.NewFileSet()
	d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
	add(t, fset, d, "z.go", "package p\n\nfunc (s *stack[T]) push(in input) int {"+body)
	add(t, fset, d, "a.go", "package p\n\nfunc (m pair[K, V]) get(in input) int {"+body)
	got := d.Clones()
	if len(got) != 1 {
		t.Fatalf("clones = %+v, want one", got)
	}
	c := got[0]
	if c.A.File != "a.go" || c.A.Decl != "pair.get" || c.B.File != "z.go" || c.B.Decl != "stack.push" {
		t.Errorf("clone = %+v, want a.go pair.get before z.go stack.push", c)
	}
	want := "lines 4-13 duplicate lines 4-13 of a.go (pair.get): move the shared statements into one function both call"
	if msg := c.Message("a.go", c.Check(false)); msg != want {
		t.Errorf("Message = %q, want %q", msg, want)
	}
}

// TestARunIsTheSizeOfItsCopy: three closures of one list share a body. Each
// later one pairs with the first, but only the runs of one pair of blocks
// widen a clone, so its range is one closure's, the size of its copy, not
// every closure's after the first (picoclaw's "lines 74-563 duplicate
// lines 47-62").
func TestARunIsTheSizeOfItsCopy(t *testing.T) {
	fset := token.NewFileSet()
	d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
	closure := "\t\tfunc(in input) int {" + strings.ReplaceAll(body, "\n}\n", "\n\t\t},\n")
	src := "package p\n\nfunc migrations() []func(input) int {\n\treturn []func(input) int{\n" +
		closure + closure + closure + "\t}\n}\n"
	add(t, fset, d, "m.go", src)
	got := d.Clones()
	if len(got) != 1 {
		t.Fatalf("clones = %+v, want one", got)
	}
	c := got[0]
	if a, b := c.A.End-c.A.Start, c.B.End-c.B.Start; a != b {
		t.Errorf("clone %d-%d of %d-%d: the later run is %d lines, its copy %d", c.B.Start, c.B.End, c.A.Start, c.A.End, b, a)
	}
	if msg := c.Message("m.go", ""); !strings.HasPrefix(msg, "lines 18-27 and 30-39 duplicate lines 6-15 of m.go (migrations)") {
		t.Errorf("Message = %q, want the third closure named as one more copy", msg)
	}
}

// TestEachCopyIsReportedOnce: four copies make three clones, each against
// the earliest copy, or the earliest of its own group when one is set.
func TestEachCopyIsReportedOnce(t *testing.T) {
	fset := token.NewFileSet()
	d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
	for _, name := range []string{"a/a.go", "b/b.go", "b/c.go", "c/d.go"} {
		add(t, fset, d, name, "package p\n\nfunc f(in input) int {"+body)
	}
	pairs := func(cs []clone.Clone) []string {
		var out []string
		for _, c := range cs {
			out = append(out, c.A.File+">"+c.B.File)
		}
		return out
	}
	if got, want := pairs(d.Clones()), []string{"a/a.go>b/b.go", "a/a.go>b/c.go", "a/a.go>c/d.go"}; !slices.Equal(got, want) {
		t.Errorf("Clones = %v, want each copy against the earliest: %v", got, want)
	}
	d.GroupBy(path.Dir)
	if got, want := pairs(d.Clones()), []string{"a/a.go>b/b.go", "b/b.go>b/c.go", "a/a.go>c/d.go"}; !slices.Equal(got, want) {
		t.Errorf("Clones grouped by directory = %v, want b/c.go against b/b.go: %v", got, want)
	}
}

func TestIncludes(t *testing.T) {
	c := clone.Config{Exempt: []string{"*_gen.go", "example.com/x/..."}}
	for _, tc := range []struct {
		pkg, file string
		want      bool
	}{
		{"example.com/y", "/src/y/y.go", true},
		{"example.com/y", "/src/y/y_test.go", false},
		{"example.com/y", "/src/y/y_gen.go", false},
		{"example.com/x/sub", "/src/x/sub/s.go", false},
		{"example.com/x_test", "/src/x/x.go", false},
	} {
		if got := c.Includes(tc.pkg, tc.file); got != tc.want {
			t.Errorf("Includes(%s, %s) = %v, want %v", tc.pkg, tc.file, got, tc.want)
		}
	}
	c.Tests = true
	if !c.Includes("example.com/y", "/src/y/y_test.go") {
		t.Error("Tests set: a _test.go file is not read")
	}
}

// TestRunsOfPlainCallsAreData repeats one statement twelve times in two
// functions, the second calling other names: a run of bare or guarded calls
// is data then, any other run is a copy.
func TestRunsOfPlainCallsAreData(t *testing.T) {
	for _, tc := range []struct {
		stmt string
		want bool
	}{
		{`fs.Var(&o.name, "name", nil, []string{"x"}, func() {})`, false},
		{`fs.Sub().Var(o.a.b, 1)`, false},
		{`fs.Var(&o.a, "help; "+o.help)`, false},
		{`fs.Var(o.a + o.b)`, true},
		{`fs.Var(&o.a, o.b+"x"+o.c)`, false},
		{`fs.Var(o.a * "x")`, true},
		{`if err := s.step(o.a); err != nil { return err }`, false},
		{`if err := s.step(); err != nil { return fmt.Errorf("step: %w", err) }`, false},
		{`fs.Var(o.a + 1)`, true},
		{`fs.Var(-o.a)`, true},
		{`fs[0].Var(o.a)`, true},
		{`if err := s.step(o.a + 1); err != nil { return err }`, true},
		{`if err := s.step(); err != nil { return err } else { o.a++ }`, true},
		{`if err := s.step(); err != nil { log(err); return err }`, true},
		{`if a, err := s.step(); err != nil { return err }`, true},
		{`if err := o.a; err != nil { return err }`, true},
		{`if err := s.step(); err == nil { return err }`, true},
		{`if err := s.step(); o.err != nil { return err }`, true},
		{`if err := s.step(); err != o.nil { return err }`, true},
		{`if err := s.step(); err != nil { o.a++ }`, true},
		{`if err := s.step(); err != nil { return err + 1 }`, true},
		{`if err := s.step(); err != nil { return s.wrap(err + 1) }`, true},
		{`if s.ok() { return nil }`, true},
		{`o.a++`, true},
	} {
		fset := token.NewFileSet()
		d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
		run := strings.Repeat(tc.stmt+"\n", 12)
		other := strings.NewReplacer("Var", "Set", "step", "other").Replace(run)
		add(t, fset, d, "a.go", "package p\n\nfunc a() error {\n"+run+"return nil\n}\n\nfunc b() error {\n"+other+"return nil\n}\n")
		if got := acrossDecls(d.Clones()); got != tc.want {
			t.Errorf("%s: reported %v, want %v", tc.stmt, got, tc.want)
		}
	}
}

func TestRunsOfPlainCallsMatchWhenSpelledAlike(t *testing.T) {
	run := strings.Repeat("fs.Var(&o.host, \"host\", \"localhost\")\n", 5)
	for _, tc := range []struct {
		b    string
		want bool
	}{
		{run, true},
		{strings.ReplaceAll(run, "o.host", "p.addr"), true},
		{strings.ReplaceAll(run, `"host"`, `"addr"`), false},
		{strings.ReplaceAll(run, "fs.Var", "fs.Set"), false},
		{strings.ReplaceAll(run, "fs.Var", "set"), false},
	} {
		fset := token.NewFileSet()
		d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
		add(t, fset, d, "a.go", "package p\n\nfunc a() {\n"+run+"}\n\nfunc b() {\n"+tc.b+"}\n")
		if got := acrossDecls(d.Clones()); got != tc.want {
			t.Errorf("b = %q: reported %v, want %v", tc.b[:40], got, tc.want)
		}
	}
}

// acrossDecls reports whether a clone joins two declarations; a run
// repeated inside one is not what these tests are about.
func acrossDecls(cs []clone.Clone) bool {
	return slices.ContainsFunc(cs, func(c clone.Clone) bool { return c.A.Decl != c.B.Decl })
}

func TestRunsOfCallsWithoutLiteralsMatchByName(t *testing.T) {
	run := strings.Repeat("r.Unregister(m.hits)\n", 6)
	for _, tc := range []struct {
		b    string
		want bool
	}{
		{run, true},
		{strings.ReplaceAll(run, "m.hits", "m.misses"), false},
	} {
		fset := token.NewFileSet()
		d := clone.NewDetector(fset, clone.Config{MinNodes: 40})
		add(t, fset, d, "a.go", "package p\n\nfunc a() {\n"+run+"}\n\nfunc b() {\n"+tc.b+"}\n")
		if got := acrossDecls(d.Clones()); got != tc.want {
			t.Errorf("b = %q: reported %v, want %v", tc.b[:20], got, tc.want)
		}
	}
}
