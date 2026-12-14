package decodeindex_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/chrisrob11/gosloplint/decodeindex"
)

func TestDefaultDecoders(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), decodeindex.Analyzer, "a")
}

func TestDecodersFlag(t *testing.T) {
	if err := decodeindex.Analyzer.Flags.Set("decoders", "custom.Codec.Split, Decode"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := decodeindex.Analyzer.Flags.Set("decoders", decodeindex.DefaultDecoders); err != nil {
			t.Error(err)
		}
	})
	analysistest.Run(t, analysistest.TestData(), decodeindex.Analyzer, "custom")
}

func TestNew(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), decodeindex.New(decodeindex.Settings{}), "a")
	a := decodeindex.New(decodeindex.Settings{Decoders: []string{"custom.Codec.Split", "Decode"}})
	analysistest.Run(t, analysistest.TestData(), a, "custom")
}
