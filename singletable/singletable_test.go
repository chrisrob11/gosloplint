package singletable_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/singletable"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), singletable.Analyzer, "a")
}
