package vocab_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/vocab"
)

func TestNoWordsReportsNothing(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), vocab.Analyzer, "unset")
}

func TestWords(t *testing.T) {
	if err := vocab.Analyzer.Flags.Set("words", "age, legacy client"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := vocab.Analyzer.Flags.Set("words", ""); err != nil {
			t.Error(err)
		}
	})
	analysistest.Run(t, analysistest.TestData(), vocab.Analyzer, "a")
}

func TestNewWithoutWordsReportsNothing(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), vocab.New(vocab.Settings{}), "unset")
}

func TestNewWords(t *testing.T) {
	a := vocab.New(vocab.Settings{Words: []string{"age", "legacy client"}})
	analysistest.Run(t, analysistest.TestData(), a, "a")
}

func TestScopeAndReplacements(t *testing.T) {
	set := func(name, v string) {
		t.Helper()
		if err := vocab.Analyzer.Flags.Set(name, v); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		set("words", "")
		set("scope", vocab.ScopeIdents)
	})
	set("words", "tenant=,TableID=RelationID")
	analysistest.Run(t, analysistest.TestData(), vocab.Analyzer, "replace")
	set("words", "tenant, TableID=RelationID, legacy client=modern client, utf8")
	set("scope", "literals,comments")
	analysistest.Run(t, analysistest.TestData(), vocab.Analyzer, "prose")
	set("scope", "literals")
	analysistest.Run(t, analysistest.TestData(), vocab.Analyzer, "literalsonly")
}

func TestNewScope(t *testing.T) {
	words := []string{"tenant", "TableID=RelationID", "legacy client=modern client", "utf8"}
	analysistest.Run(t, analysistest.TestData(), vocab.New(vocab.Settings{Words: words, Scope: []string{"literals", "comments"}}), "prose")
	analysistest.Run(t, analysistest.TestData(), vocab.New(vocab.Settings{Words: []string{"tenant="}, Scope: []string{"literals"}}), "literalsonly")
}

func TestUnknownScope(t *testing.T) {
	if err := (vocab.Settings{Scope: []string{"strings"}}).Validate(); err == nil {
		t.Error("Validate accepted an unknown scope")
	}
	if err := vocab.Analyzer.Flags.Set("scope", "strings"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := vocab.Analyzer.Flags.Set("scope", vocab.ScopeIdents); err != nil {
			t.Error(err)
		}
	})
	if _, err := vocab.Analyzer.Run(nil); err == nil {
		t.Error("Run with an unknown scope returned no error")
	}
	defer func() {
		if recover() == nil {
			t.Error("New with an unknown scope did not panic")
		}
	}()
	vocab.New(vocab.Settings{Scope: []string{"strings"}})
}
