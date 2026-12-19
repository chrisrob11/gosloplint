package fixture

import "errors"

// TestCase is what every builder returns.
type TestCase interface{ Run() error }

type definition struct{ Kind, Expected string }

type completionCase struct{ expected string }

func (completionCase) Run() error { return nil }

type jsonCase struct{ expected string }

func (jsonCase) Run() error { return nil }

type toolCase struct{ expected string }

func (toolCase) Run() error { return nil }

// newCompletionCase, newJSONCase and newToolCase share one func type, which
// a switch picks among: each returns the interface. From pentagi.
func newCompletionCase(def definition) (TestCase, error) {
	if def.Expected == "" {
		return nil, errors.New("no expected text")
	}
	return completionCase{def.Expected}, nil
}

func newJSONCase(def definition) (TestCase, error) {
	if def.Expected == "" {
		return nil, errors.New("no expected JSON")
	}
	return jsonCase{def.Expected}, nil
}

func newToolCase(def definition) (TestCase, error) {
	if def.Expected == "" {
		return nil, errors.New("no expected call")
	}
	return toolCase{def.Expected}, nil
}

func buildCase(def definition) (TestCase, error) {
	switch def.Kind {
	case "json":
		return newJSONCase(def)
	case "tool":
		return newToolCase(def)
	}
	return newCompletionCase(def)
}

// archiveStore is read back from; tests replace archiveBucket with a func
// returning a fake. From magpie.
type archiveStore interface{ Open(name string) error }

type syncBucket struct{}

func (syncBucket) Open(string) error { return nil }

var archiveBucket = func() (archiveStore, bool) {
	return syncBucket{}, true
}
