package only_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/only"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), only.Analyzer,
		"lib", "lib/sub", "lib/bad", "app/allowed", "app/allowedx", "app/other", "app/caller")
}
