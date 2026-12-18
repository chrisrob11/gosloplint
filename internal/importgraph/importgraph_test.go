package importgraph

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

// load writes a module, top imports mid imports leaf, and side imports leaf
// only from its test; and loads it with tests.
func load(t *testing.T) (string, []*packages.Package) {
	t.Helper()
	dir := t.TempDir()
	for path, content := range map[string]string{
		"go.mod":            "module example.com/m\n\ngo 1.22\n",
		"leaf/leaf.go":      "package leaf\n\nfunc F() {}\n",
		"leaf/leaf_test.go": "package leaf_test\n\nimport \"example.com/m/leaf\"\n\nvar _ = leaf.F\n",
		"leaf/notes.txt":    "",
		"mid/mid.go":        "package mid\n\nimport \"example.com/m/leaf\"\n\nvar _ = leaf.F\n",
		"top/top.go":        "package top\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/m/mid\"\n)\n\nvar _ = fmt.Sprint\nvar _ = mid.X\n",
		"mid/x.go":          "package mid\n\nvar X int\n",
		"side/side.go":      "package side\n",
		"side/side_test.go": "package side\n\nimport \"example.com/m/leaf\"\n\nvar _ = leaf.F\n",
	} {
		file := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports, Tests: true, Dir: dir}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	return dir, pkgs
}

func TestFanIn(t *testing.T) {
	_, pkgs := load(t)
	g := New(pkgs)
	for _, tc := range []struct {
		path               string
		direct, transitive int
	}{
		{"example.com/m/leaf", 1, 2}, // mid directly, top through mid; side's test does not count
		{"example.com/m/mid", 1, 1},
		{"example.com/m/top", 0, 0},
		{"example.com/m/side", 0, 0},
		{"fmt", 0, 0}, // outside the module
	} {
		if d, tr := g.FanIn(tc.path); d != tc.direct || tr != tc.transitive {
			t.Errorf("FanIn(%s) = %d, %d, want %d, %d", tc.path, d, tr, tc.direct, tc.transitive)
		}
	}
}

func TestFanOutAndPackages(t *testing.T) {
	_, pkgs := load(t)
	g := New(pkgs)
	want := []string{"example.com/m/leaf", "example.com/m/mid", "example.com/m/side", "example.com/m/top"}
	if got := g.Packages(); !slices.Equal(got, want) {
		t.Errorf("Packages() = %v, want %v", got, want)
	}
	for path, want := range map[string]int{
		"example.com/m/top":  1, // mid; fmt is outside the module
		"example.com/m/mid":  1,
		"example.com/m/leaf": 0,
		"example.com/m/side": 0, // its test's import does not count
		"fmt":                0,
	} {
		if got := g.FanOut(path); got != want {
			t.Errorf("FanOut(%s) = %d, want %d", path, got, want)
		}
	}
}

func TestImportsAndImporters(t *testing.T) {
	_, pkgs := load(t)
	g := New(pkgs)
	if got := g.Imports("example.com/m/top"); !slices.Equal(got, []string{"example.com/m/mid"}) {
		t.Errorf("Imports(top) = %v, want [mid]", got)
	}
	if got := g.Importers("example.com/m/leaf"); !slices.Equal(got, []string{"example.com/m/mid"}) {
		t.Errorf("Importers(leaf) = %v, want [mid]: side's test does not count", got)
	}
	if got := g.Imports("example.com/m/leaf"); len(got) != 0 {
		t.Errorf("Imports(leaf) = %v, want none", got)
	}
	g.Importers("example.com/m/leaf")[0] = "changed"
	if got := g.Importers("example.com/m/leaf"); got[0] != "example.com/m/mid" {
		t.Errorf("Importers handed out the graph's own slice: now %v", got)
	}
}

func TestPackageOf(t *testing.T) {
	dir, pkgs := load(t)
	g := New(pkgs)
	for file, want := range map[string]string{
		"leaf/leaf.go":      "example.com/m/leaf",
		"leaf/leaf_test.go": "example.com/m/leaf", // the external test package's file
		"leaf/notes.txt":    "example.com/m/leaf",
		"leaf/new.go":       "example.com/m/leaf", // a file the load did not see, in the package's directory
		"side/side_test.go": "example.com/m/side",
	} {
		if got, ok := g.PackageOf(filepath.Join(dir, file)); !ok || got != want {
			t.Errorf("PackageOf(%s) = %q, %v, want %q", file, got, ok, want)
		}
	}
	for _, file := range []string{filepath.Join(dir, "go.mod"), filepath.Join(dir, "missing", "x.go")} {
		if got, ok := g.PackageOf(file); ok {
			t.Errorf("PackageOf(%s) = %q, want none", file, got)
		}
	}
	t.Chdir(dir)
	if got, ok := g.PackageOf("mid/mid.go"); !ok || got != "example.com/m/mid" {
		t.Errorf("PackageOf a relative path = %q, %v, want example.com/m/mid", got, ok)
	}
}

func TestImportsDependsOnAndTestImports(t *testing.T) {
	_, pkgs := load(t)
	g := New(pkgs)
	const top, mid, leaf, side = "example.com/m/top", "example.com/m/mid", "example.com/m/leaf", "example.com/m/side"
	for _, tc := range []struct {
		from, to                    string
		imports, dependsOn, testImp bool
	}{
		{top, mid, true, true, false},   // top has no test
		{top, leaf, false, true, false}, // through mid only
		{mid, top, false, false, false},
		{leaf, top, false, false, false},
		{side, leaf, false, false, true},  // from its test only
		{leaf, leaf, false, false, false}, // leaf_test importing leaf is no edge
	} {
		if got := slices.Contains(g.Imports(tc.from), tc.to); got != tc.imports {
			t.Errorf("Imports(%s, %s) = %v, want %v", tc.from, tc.to, got, tc.imports)
		}
		if got := g.DependsOn(tc.from, tc.to); got != tc.dependsOn {
			t.Errorf("DependsOn(%s, %s) = %v, want %v", tc.from, tc.to, got, tc.dependsOn)
		}
		if got := g.TestImports(tc.from, tc.to); got != tc.testImp {
			t.Errorf("TestImports(%s, %s) = %v, want %v", tc.from, tc.to, got, tc.testImp)
		}
	}
}

func TestTestImporters(t *testing.T) {
	_, pkgs := load(t)
	g := New(pkgs)
	if got := g.TestImporters("example.com/m/leaf"); !slices.Equal(got, []string{"example.com/m/side"}) {
		t.Errorf("TestImporters(leaf) = %v, want [side]: leaf's own test is no importer", got)
	}
	if got := g.TestImporters("example.com/m/top"); len(got) != 0 {
		t.Errorf("TestImporters(top) = %v, want none", got)
	}
}
