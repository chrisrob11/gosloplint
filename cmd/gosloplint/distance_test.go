package main

import (
	"strings"
	"testing"
)

// distanceModule writes a module of five packages and moves into it: c,
// concrete, imported by top, b and abs; abs, one interface nothing imports;
// top importing b; and d, importing nothing and imported by nothing.
func distanceModule(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	write(t, "go.mod", "module example.com/m\n\ngo 1.22\n")
	write(t, "c/c.go", "package c\n\ntype T struct{}\n")
	write(t, "abs/abs.go", "package abs\n\nimport \"example.com/m/c\"\n\ntype I interface{ M() c.T }\n")
	write(t, "b/b.go", "package b\n\nimport \"example.com/m/c\"\n\ntype B struct{ t c.T }\n\ntype A = B\n")
	write(t, "top/top.go", "package top\n\nimport (\n\t\"example.com/m/b\"\n\t\"example.com/m/c\"\n)\n\nvar _ b.B\n\nvar _ c.T\n")
	write(t, "d/d.go", "package d\n")
}

// table is out's rows, each split into its fields.
func table(out string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		rows = append(rows, strings.Fields(line))
	}
	return rows
}

func TestDistance(t *testing.T) {
	distanceModule(t)
	head := "package Ca Ce I A D zone"
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{nil, []string{
			head,
			"example.com/m/c 3 0 0.00 0.00 (0/1) 1.00 pain",
			"example.com/m/abs 0 1 1.00 1.00 (1/1) 1.00 useless",
			"example.com/m/b 1 1 0.50 0.00 (0/1) 0.50",
			"example.com/m/top 0 2 1.00 0.00 (0/0) 0.00",
			"example.com/m/d 0 0 - 0.00 (0/0) -",
		}},
		{[]string{"-pain-ca", "4"}, []string{
			head,
			"example.com/m/c 3 0 0.00 0.00 (0/1) 1.00",
			"example.com/m/abs 0 1 1.00 1.00 (1/1) 1.00 useless",
			"example.com/m/b 1 1 0.50 0.00 (0/1) 0.50",
			"example.com/m/top 0 2 1.00 0.00 (0/0) 0.00",
			"example.com/m/d 0 0 - 0.00 (0/0) -",
		}},
		{[]string{"-zone", "0.5", "-pain-ca", "1", "./b", "./d"}, []string{
			head,
			"example.com/m/b 1 1 0.50 0.00 (0/1) 0.50 pain",
			"example.com/m/d 0 0 - 0.00 (0/0) -",
		}},
	} {
		code, out, errOut := expCmd(append([]string{"distance"}, tc.args...)...)
		if code != 0 {
			t.Errorf("distance %v = %d, stderr %q, want 0", tc.args, code, errOut)
		}
		got := table(out)
		if len(got) != len(tc.want) {
			t.Errorf("distance %v:\n%s\nwant %d rows", tc.args, out, len(tc.want))
			continue
		}
		for i, w := range tc.want {
			if strings.Join(got[i], " ") != w {
				t.Errorf("distance %v row %d = %q, want %q", tc.args, i, strings.Join(got[i], " "), w)
			}
		}
	}
}
