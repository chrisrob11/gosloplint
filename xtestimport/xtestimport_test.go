package xtestimport_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/xtestimport"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), xtestimport.Analyzer,
		"leftover", "imported", "dotimport", "blankimport", "onlyxtest", "internaltest", "tagged", "cycle", "doconly", "e2e")
}
