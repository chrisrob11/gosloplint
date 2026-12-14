package errtemplate_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/errtemplate"
)

var fixtureSettings = errtemplate.Settings{
	Ctor:     "errcode.Table.New",
	Optional: "[]",
	Reserved: []string{"op", "err"},
}

var plainSettings = errtemplate.Settings{
	Ctor:        "plain.Messages.Errorf",
	CodeArg:     1,
	Field:       "Unused",
	Placeholder: `%\((\w+)\)`,
	Optional:    "<>",
	Reserved:    []string{"op"},
	Attrs:       []string{"plain.F"},
}

func TestNew(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), errtemplate.New(fixtureSettings), "fixture")
	analysistest.Run(t, analysistest.TestData(), errtemplate.New(plainSettings), "plain")
}

func TestFlags(t *testing.T) {
	flags := errtemplate.Analyzer.Flags
	set := func(name, v string) {
		t.Helper()
		if err := flags.Set(name, v); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, name := range []string{"ctor", "field", "placeholder", "optional", "reserved", "attrs"} {
			set(name, "")
		}
		set("code-arg", "0")
	})
	set("ctor", "errcode.Table.New")
	set("optional", "[]")
	set("reserved", "op,err")
	analysistest.Run(t, analysistest.TestData(), errtemplate.Analyzer, "fixture")
	set("ctor", "plain.Messages.Errorf")
	set("code-arg", "1")
	set("placeholder", `%\((\w+)\)`)
	set("optional", "<>")
	set("reserved", "op")
	set("attrs", "plain.F")
	analysistest.Run(t, analysistest.TestData(), errtemplate.Analyzer, "plain")
}

// TestNoCtorReportsNothing: off by default means silent.
func TestNoCtorReportsNothing(t *testing.T) {
	for _, res := range analysistest.Run(&quiet{T: t}, analysistest.TestData(), errtemplate.Analyzer, "fixture") {
		if len(res.Diagnostics) != 0 {
			t.Errorf("no ctor: %d diagnostics, want none", len(res.Diagnostics))
		}
	}
}

type quiet struct{ *testing.T }

func (q *quiet) Errorf(string, ...any) {}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		s    errtemplate.Settings
		want string
	}{
		{errtemplate.Settings{Ctor: "errcode.New"}, "want pkg/path.Type.Method"},
		{errtemplate.Settings{Ctor: "errcode.Table.New."}, "want pkg/path.Type.Method"},
		{errtemplate.Settings{Ctor: "errcode..New"}, "want pkg/path.Type.Method"},
		{errtemplate.Settings{Ctor: "e.T.New", CodeArg: -1}, "code-arg is negative"},
		{errtemplate.Settings{Ctor: "e.T.New", Placeholder: "("}, "placeholder:"},
		{errtemplate.Settings{Ctor: "e.T.New", Placeholder: `\{\w+\}`}, "has no group for the key"},
		{errtemplate.Settings{Ctor: "e.T.New", Optional: "["}, "want two characters"},
	} {
		if err := tc.s.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Validate(%+v) = %v, want an error containing %q", tc.s, err, tc.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("New with invalid settings did not panic")
		}
	}()
	errtemplate.New(errtemplate.Settings{Ctor: "x"})
}

func TestRunRejectsInvalidFlags(t *testing.T) {
	if err := errtemplate.Analyzer.Flags.Set("ctor", "x"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errtemplate.Analyzer.Flags.Set("ctor", ""); err != nil {
			t.Error(err)
		}
	})
	if _, err := errtemplate.Analyzer.Run(nil); err == nil {
		t.Error("Run with a malformed -ctor returned no error")
	}
}
