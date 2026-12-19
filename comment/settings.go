package comment

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The checks, by the name Settings.Disable and each message use; each is
// also its findings' category. Length is a doc comment over its kind's
// limit, or a comment attached to no declaration; Field a struct field's
// doc; Inline a block inside a declaration outside any function body; Body
// a long block in a body above code a function could take; Narrates a run
// of comments narrating each step of a body.
const (
	Length   = "length"
	Field    = "field"
	Inline   = "inline"
	Body     = "body"
	Narrates = "narrates"
	Density  = "density"
	// BodyDoc, BodyWhy and BodyHistory are long comments in a body whose
	// fix is not to extract code: one opening a function, to move into its
	// doc; one with nothing to extract below it, to trim to its why; one
	// recounting history, to cut. Disabling body disables them too.
	BodyDoc     = "body-doc"
	BodyWhy     = "body-why"
	BodyHistory = "body-history"
	// NarratesTest is a run of numbered steps in a test, each stating a
	// rule, to make subtests of. Disabling narrates disables it too.
	NarratesTest = "narrates-test"
	// DeadCode is a long comment that is mostly commented-out Go: code to
	// delete, which git keeps, or to restore, not prose to trim.
	DeadCode = "dead-code"
)

// Checks is every check.
var Checks = []string{Length, Field, Inline, Body, Narrates, Density, BodyDoc, BodyWhy, BodyHistory, NarratesTest, DeadCode}

// parent is the check a case of it falls under.
var parent = map[string]string{BodyDoc: Body, BodyWhy: Body, BodyHistory: Body, NarratesTest: Narrates}

// The defaults a zero Settings field takes.
const (
	DefaultDensity         = 20
	DefaultDensityMinLines = 100
)

// Settings configures an Analyzer built by New. The zero value is the
// defaults.
type Settings struct {
	// Disable names checks not to run.
	Disable []string
	// Limits are the per-kind block limits; a zero field is its default.
	Limits Limits
	// Density is the per-package ceiling, in percent of the non-blank lines
	// of its non-test files that are comment. Zero means DefaultDensity.
	Density int
	// DensityMinLines is the size, in non-blank lines, below which a package
	// is not held to the ceiling. Zero means DefaultDensityMinLines.
	DensityMinLines int
}

// Validate reports an unknown check, a negative number, and a ceiling over
// 100%.
func (s Settings) Validate() error {
	for i, d := range s.Disable {
		if !slices.Contains(Checks, d) {
			return fmt.Errorf("disable[%d]: unknown check %q (known: %s)", i, d, strings.Join(Checks, ", "))
		}
	}
	if err := s.Limits.validate(); err != nil {
		return err
	}
	switch {
	case s.Density < 0 || s.Density > 100:
		return fmt.Errorf("density: %d is not a percentage from 1 to 100", s.Density)
	case s.DensityMinLines < 0:
		return fmt.Errorf("density-min-lines: %d is negative", s.DensityMinLines)
	}
	return nil
}

func (s Settings) enabled(check string) bool {
	return !slices.Contains(s.Disable, check) && (parent[check] == "" || s.enabled(parent[check]))
}

func (s Settings) density() int { return cmp.Or(s.Density, DefaultDensity) }

func (s Settings) densityMinLines() int { return cmp.Or(s.DensityMinLines, DefaultDensityMinLines) }
