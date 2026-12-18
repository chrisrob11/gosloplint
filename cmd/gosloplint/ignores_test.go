package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// ignoresModule writes a module holding one directive of each kind, a
// vacuous reason and a missing one, and moves into it.
func ignoresModule(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	write(t, "go.mod", "//gosloplint:ignore layout:tinymodule released on its own cadence\nmodule example.com/m\n\ngo 1.22\n")
	write(t, "a/a.go", "package a\n\n//gosloplint:ignore emptyid an empty ID is every user\nvar A int\n\n"+
		"//gosloplint:ignore steer:returns-any false positive\nvar B int\n\n//gosloplint:ignore\nvar C int\n\n"+
		"// D is documented.\n//\n//gosloplint:comment-ok the grammar is the spec\nvar D int\n")
	write(t, "a/a_test.go", "package a\n\nimport \"testing\"\n\n//gosloplint:dupl-ok intentional\nfunc helper() {}\n\nfunc TestX(t *testing.T) {\n\t//emptyskip:ok: the fixture has no server\n\tt.Skip()\n}\n")
	write(t, "a/a_windows.go", "package a\n\n//gosloplint:ignore nosuch it runs on windows only\nvar W int\n")
}

func TestIgnoresLists(t *testing.T) {
	ignoresModule(t)
	var out, errOut bytes.Buffer
	if code := runIgnores(nil, &out, &errOut); code != 0 {
		t.Fatalf("ignores = %d, %s", code, errOut.String())
	}
	want := "a/a.go:3: //gosloplint:ignore emptyid an empty ID is every user\n" +
		"a/a.go:6: //gosloplint:ignore steer:returns-any false positive  [suppresses nothing: the reason says nothing]\n" +
		"a/a.go:9: //gosloplint:ignore  [suppresses nothing: no reason]\n" +
		"a/a.go:14: //gosloplint:comment-ok the grammar is the spec\n" +
		"a/a_test.go:5: //gosloplint:dupl-ok intentional  [suppresses nothing: the reason says nothing]\n" +
		"a/a_test.go:9: //emptyskip:ok the fixture has no server\n" +
		"a/a_windows.go:3: //gosloplint:ignore nosuch it runs on windows only  [suppresses nothing: names unknown analyzer \"nosuch\" (known: " +
		"cannotfail, comment, ctxthread, decodeindex, dupl, emptyid, emptyskip, errorigin, errtemplate, errtext, exp, fileplace, layout, " +
		"loopwait, narration, oneowner, only, selfassert, singletable, steer, testhelper, testsleep, vocab, xtestimport)]\n" +
		"go.mod:1: //gosloplint:ignore layout:tinymodule released on its own cadence\n"
	if out.String() != want {
		t.Errorf("ignores printed\n%s\nwant\n%s", out.String(), want)
	}
	if got := errOut.String(); got != "gosloplint ignores: 8 directive(s), 4 of them suppressing nothing\n" {
		t.Errorf("ignores summary = %q", got)
	}
}

func TestIgnoresJSON(t *testing.T) {
	ignoresModule(t)
	var out, errOut bytes.Buffer
	if code := runIgnores([]string{"-json", "./a"}, &out, &errOut); code != 0 {
		t.Fatalf("ignores -json = %d, %s", code, errOut.String())
	}
	var got []exemption
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := exemption{File: "a/a.go", Line: 6, Kind: "gosloplint:ignore", Analyzer: "steer", Check: "returns-any", Reason: "false positive", Problem: "the reason says nothing"}
	if len(got) != 8 || got[1] != want || !got[0].Honoured || got[0].Problem != "" {
		t.Errorf("ignores -json = %+v, want 8 with %+v second, the first honoured", got, want)
	}
}

func TestIgnoresFails(t *testing.T) {
	ignoresModule(t)
	var out, errOut bytes.Buffer
	if code := runIgnores([]string{"./nosuch"}, &out, &errOut); code != 2 || errOut.Len() == 0 {
		t.Errorf("ignores ./nosuch = %d, %q, want 2 and an error", code, errOut.String())
	}
	if code := runIgnores([]string{"-x"}, &out, &errOut); code != 2 {
		t.Errorf("ignores -x = %d, want 2", code)
	}
	write(t, "a/bad.go", "package a\n\nfunc {\n")
	if code := runIgnores([]string{"./a"}, &out, &errOut); code != 2 {
		t.Errorf("ignores on a file that does not parse = %d, want 2", code)
	}
}
