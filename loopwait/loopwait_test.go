package loopwait_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/loopwait"
)

func TestDefaults(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), loopwait.Analyzer, "a")
}

func TestFlags(t *testing.T) {
	set := func(name, v string) {
		t.Helper()
		if err := loopwait.Analyzer.Flags.Set(name, v); err != nil {
			t.Fatal(err)
		}
	}
	set("create", "custom.Client.Load")
	set("resolve", "Await")
	t.Cleanup(func() {
		set("create", loopwait.DefaultCreate)
		set("resolve", loopwait.DefaultResolve)
	})
	analysistest.Run(t, analysistest.TestData(), loopwait.Analyzer, "custom")
}

func TestNew(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), loopwait.New(loopwait.Settings{}), "a")
	a := loopwait.New(loopwait.Settings{Create: []string{"custom.Client.Load"}, Resolve: []string{"Await"}})
	analysistest.Run(t, analysistest.TestData(), a, "custom")
}
