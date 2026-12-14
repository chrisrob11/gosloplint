package ctxthread_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/ctxthread"
)

var txSettings = ctxthread.Settings{
	Capability: "txn.Tx",
	Openers:    []string{"txn.DB.Transact", "txn.DB.ReadTransact", "txn.Begin"},
}

func TestCapabilityFlags(t *testing.T) {
	set := func(name, v string) {
		t.Helper()
		if err := ctxthread.Analyzer.Flags.Set(name, v); err != nil {
			t.Fatal(err)
		}
	}
	set("capability", "txn.Tx")
	set("openers", "txn.DB.Transact,txn.DB.ReadTransact,txn.Begin")
	t.Cleanup(func() {
		set("capability", "")
		set("openers", "")
		set("nested-only", "false")
	})
	analysistest.Run(t, analysistest.TestData(), ctxthread.Analyzer, "capability", "capmain")
	set("nested-only", "true")
	analysistest.Run(t, analysistest.TestData(), ctxthread.Analyzer, "capnested")
}

func TestNew(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ctxthread.New(ctxthread.Settings{}), "a", "mainpkg")
	analysistest.Run(t, analysistest.TestData(), ctxthread.New(txSettings), "capability", "capmain")
	nested := txSettings
	nested.NestedOnly = true
	analysistest.Run(t, analysistest.TestData(), ctxthread.New(nested), "capnested")
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		s    ctxthread.Settings
		want string
	}{
		{ctxthread.Settings{Openers: []string{"txn.Begin"}}, "openers and nested-only need a capability"},
		{ctxthread.Settings{NestedOnly: true}, "openers and nested-only need a capability"},
		{ctxthread.Settings{Capability: "Tx", Openers: []string{"txn.Begin"}}, `capability "Tx": want pkg/path.Type`},
		{ctxthread.Settings{Capability: "example.com/txn.", Openers: []string{"txn.Begin"}}, "want pkg/path.Type"},
		{ctxthread.Settings{Capability: "example.com/txn"}, "want pkg/path.Type"},
		{ctxthread.Settings{Capability: "txn.Tx"}, "capability txn.Tx: needs openers"},
		{ctxthread.Settings{Capability: "txn.Tx", Openers: []string{"Begin"}}, `opener "Begin": want pkg/path.Func or pkg/path.Type.Method`},
	} {
		err := tc.s.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Validate(%+v) = %v, want it to contain %q", tc.s, err, tc.want)
		}
	}
	if err := txSettings.Validate(); err != nil {
		t.Errorf("Validate(txSettings) = %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("New with invalid settings did not panic")
		}
	}()
	ctxthread.New(ctxthread.Settings{Capability: "txn.Tx"})
}

func TestRunRejectsInvalidFlags(t *testing.T) {
	if err := ctxthread.Analyzer.Flags.Set("nested-only", "true"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ctxthread.Analyzer.Flags.Set("nested-only", "false"); err != nil {
			t.Error(err)
		}
	})
	_, err := ctxthread.Analyzer.Run(nil)
	if err == nil {
		t.Error("Run with -nested-only and no -capability returned no error")
	}
}
