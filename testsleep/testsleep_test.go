package testsleep_test

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/testsleep"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), testsleep.Analyzer, "a", "dialsout", "barrier/integration")
}

// TestGoVersion checks that a module on Go 1.23 is not told to use
// testing/synctest, which it does not have.
func TestGoVersion(t *testing.T) {
	analysistest.Run(t, filepath.Join(analysistest.TestData(), "go123"), testsleep.Analyzer, "./...")
}
