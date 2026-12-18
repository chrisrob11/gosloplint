package ignore_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/internal/ignore"
)

// reporter is an analyzer reporting every declared name, package clauses
// included, starting with one of prefixes, its category the prefix when
// categorize is set.
func reporter(name string, categorize bool, prefixes ...string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: name,
		Doc:  name + ": test reporter",
		Run: func(pass *analysis.Pass) (any, error) {
			report := func(id *ast.Ident) {
				for _, p := range prefixes {
					if strings.HasPrefix(id.Name, p) {
						cat := ""
						if categorize {
							cat = p
						}
						pass.Report(analysis.Diagnostic{Pos: id.Pos(), Category: cat, Message: p + ": " + id.Name})
					}
				}
			}
			for id := range pass.TypesInfo.Defs {
				report(id)
			}
			return nil, nil
		},
	}
}

var known = map[string][]string{"fake": {"one", "two", "far"}, "plain": nil, "other": nil}

func TestDirectives(t *testing.T) {
	wrapped := ignore.Wrap([]*analysis.Analyzer{reporter("fake", true, "one", "two"), reporter("plain", false, "plain")}, known,
		map[string][]string{"fake": {"far"}})
	analysistest.Run(t, analysistest.TestData(), wrapped[0], "onepkg")
	analysistest.Run(t, analysistest.TestData(), wrapped[1], "second")
}

// TestCovers checks a directive's lines directly, as gosloplint dupl reads
// them: one with no reason or of another check covers nothing.
func TestCovers(t *testing.T) {
	fset := token.NewFileSet()
	src := "package p\n\n//gosloplint:ignore dupl\nvar a int\n\n//gosloplint:ignore dupl:x why\nvar b int\n\n//gosloplint:ignore dupl why\nvar c int\n"
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	dirs := ignore.Parse(fset, f)
	if len(dirs) != 3 {
		t.Fatalf("%d directives, want 3", len(dirs))
	}
	for i, want := range []bool{false, false, true} {
		v := f.Decls[i].(*ast.GenDecl).Specs[0].(*ast.ValueSpec).Names[0]
		if got := dirs[i].Covers(fset, "", v.Pos()); got != want {
			t.Errorf("directive %d covers %s: %v, want %v", i, v.Name, got, want)
		}
		if dirs[i].Covers(fset, "", token.NoPos) {
			t.Errorf("directive %d covers no position", i)
		}
	}
}

// TestParseMod checks the lines each directive of a go.mod covers: the
// statement its comment is attached to, the whole of a block, and else its
// own line and the next.
func TestParseMod(t *testing.T) {
	const src = `//gosloplint:ignore layout:tinymodule kept apart on purpose
module example.com/m

go 1.22

//gosloplint:ignore layout:stalereplace the fork comes back next release
replace (
	example.com/a => ../a
	example.com/b => ../b
)

replace (
	//gosloplint:ignore layout c is vendored by a script
	example.com/c => ../c
	example.com/d => ../d //gosloplint:ignore layout d too
	example.com/e => ../e
	// not a directive
)

//gosloplint:ignore layout standalone

require example.com/f v1.0.0 // indirect
//gosloplint:ignore layout trailing
`
	fset := token.NewFileSet()
	tf := fset.AddFile("go.mod", -1, len(src))
	tf.SetLinesForContent([]byte(src))
	f, err := modfile.Parse("go.mod", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	dirs := ignore.ParseMod(tf, f.Syntax)
	if len(dirs) != 6 {
		t.Fatalf("%d directives, want 6", len(dirs))
	}
	line := func(n int) token.Pos { return tf.LineStart(n) }
	for _, tc := range []struct {
		dir   int
		line  int
		check string
		want  bool
	}{
		{0, 2, "tinymodule", true},    // the module line below it
		{0, 2, "stalereplace", false}, // another check
		{1, 8, "stalereplace", true},  // inside the block it sits above
		{1, 9, "stalereplace", true},
		{1, 10, "stalereplace", true}, // the block's closing paren
		{1, 11, "stalereplace", false},
		{2, 14, "stalereplace", true}, // the line below it
		{2, 15, "stalereplace", false},
		{3, 15, "", true}, // the line it ends
		{3, 16, "", true}, // and the line below, as in Go source
		{3, 17, "", false},
		{4, 20, "", true},  // its own line
		{4, 21, "", true},  // and the blank line below
		{4, 22, "", false}, // not the require after the blank line
		{5, 23, "", true},  // a comment after the last statement covers its own line
	} {
		if got := dirs[tc.dir].Covers(fset, tc.check, line(tc.line)); got != tc.want {
			t.Errorf("directive %d (%s) covers line %d for %q: %v, want %v", tc.dir, dirs[tc.dir].Reason, tc.line, tc.check, got, tc.want)
		}
	}
	if d := dirs[0]; d.Analyzer != "layout" || d.Check != "tinymodule" || d.Reason != "kept apart on purpose" || fset.Position(d.Pos).Line != 1 {
		t.Errorf("first directive = %+v at %v", d, fset.Position(d.Pos))
	}
}

// TestVacuous: a reason made only of phrases that fit any finding says
// nothing; one with any other word says something.
func TestVacuous(t *testing.T) {
	for reason, want := range map[string]bool{
		"false positive":                 true,
		"FP":                             true,
		"intentional.":                   true,
		"this is intended":               true,
		"by design, ok":                  true,
		"n/a":                            true,
		"It's fine here":                 true,
		"false-positive; not a bug!":     true,
		"todo":                           true,
		"...":                            true,
		"see above":                      true,
		"legacy":                         true,
		"the plugin API takes a Handler": false,
		"an empty userID purges nothing, by design": false,
		"intentional: the caller retries":           false,
		"legacy wire format":                        false,
		"ok for tests":                              false,
	} {
		if got := ignore.Vacuous(reason); got != want {
			t.Errorf("Vacuous(%q) = %v, want %v", reason, got, want)
		}
	}
}

// TestWrapSetsTheURL: every finding a wrapped analyzer reports carries the
// URL of its check's guidance, and a directive's own finding that of the
// ignore doc; an analyzer gosloplint has no doc for gets none.
func TestWrapSetsTheURL(t *testing.T) {
	report := func(name, category string) *analysis.Analyzer {
		return &analysis.Analyzer{Name: name, Doc: name + ": test", Run: func(pass *analysis.Pass) (any, error) {
			pass.Report(analysis.Diagnostic{Category: category, Message: "m"})
			return nil, nil
		}}
	}
	const docs = "https://github.com/chrisrob11/gosloplint/blob/main/docs/"
	src := "package p\n\n//gosloplint:ignore ctxthread fine\nvar a int\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		a    *analysis.Analyzer
		want []string
	}{
		{report("ctxthread", "struct-field"), []string{docs + "ignore.md", docs + "analyzers/ctxthread.md#struct-field"}},
		{report("testsleep", ""), []string{docs + "analyzers/testsleep.md#how-to-fix"}},
		{report("fake", ""), []string{""}},
	} {
		w := ignore.Wrap([]*analysis.Analyzer{tc.a}, map[string][]string{"ctxthread": {"struct-field"}, "testsleep": nil, "fake": nil}, nil)[0]
		var got []string
		pass := &analysis.Pass{Fset: fset, Files: []*ast.File{f}, Report: func(d analysis.Diagnostic) { got = append(got, d.URL) }}
		if _, err := w.Run(pass); err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s: URLs %q, want %q", tc.a.Name, got, tc.want)
		}
		if tc.a.Name == "ctxthread" && w.URL != docs+"analyzers/ctxthread.md#how-to-fix" {
			t.Errorf("ctxthread's URL = %q, want its How to fix", w.URL)
		}
	}
}

func TestProblemAndStale(t *testing.T) {
	fset := token.NewFileSet()
	src := "package p\n\n//gosloplint:ignore fake:one why\n//gosloplint:ignore fake:nine why\n//gosloplint:ignore fake:one\n//gosloplint:ignore nope why\n//gosloplint:ignore\n//gosloplint:ignore fake:one by design\nvar a int\n"
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	dirs := ignore.Parse(fset, f)
	for i, want := range []string{"", `has no check "nine"`, "needs a reason", `unknown analyzer "nope"`, "names no analyzer",
		`"by design" is no reason, it would fit any finding: name why this code is right as it is, one of the cases ` +
			"`gosloplint explain fake:one` lists"} {
		if got := ignore.Problem(dirs[i], known); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("Problem(directive %d) = %q, want %q", i, got, want)
		}
	}
	if got, want := ignore.Stale(dirs[0]), "//gosloplint:ignore fake:one suppresses no fake finding: delete it"; got != want {
		t.Errorf("Stale = %q, want %q", got, want)
	}
	if got, want := ignore.Misplaced(dirs[0], "up"), "//gosloplint:ignore fake:one covers nothing here: move it up"; got != want {
		t.Errorf("Misplaced = %q, want %q", got, want)
	}
}
