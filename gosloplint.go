// Package gosloplint collects the gosloplint analyzers, each a standard
// golang.org/x/tools/go/analysis Analyzer.
package gosloplint

import (
	"embed"
	"slices"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/cannotfail"
	"github.com/chrisrob11/gosloplint/comment"
	"github.com/chrisrob11/gosloplint/ctxthread"
	"github.com/chrisrob11/gosloplint/decodeindex"
	"github.com/chrisrob11/gosloplint/dupl"
	"github.com/chrisrob11/gosloplint/emptyid"
	"github.com/chrisrob11/gosloplint/emptyskip"
	"github.com/chrisrob11/gosloplint/errorigin"
	"github.com/chrisrob11/gosloplint/errtemplate"
	"github.com/chrisrob11/gosloplint/errtext"
	"github.com/chrisrob11/gosloplint/fileplace"
	"github.com/chrisrob11/gosloplint/loopwait"
	"github.com/chrisrob11/gosloplint/narration"
	"github.com/chrisrob11/gosloplint/oneowner"
	"github.com/chrisrob11/gosloplint/only"
	"github.com/chrisrob11/gosloplint/selfassert"
	"github.com/chrisrob11/gosloplint/singletable"
	"github.com/chrisrob11/gosloplint/steer"
	"github.com/chrisrob11/gosloplint/testhelper"
	"github.com/chrisrob11/gosloplint/testsleep"
	"github.com/chrisrob11/gosloplint/vocab"
	"github.com/chrisrob11/gosloplint/xtestimport"
)

// Analyzers returns every gosloplint analyzer.
func Analyzers() []*analysis.Analyzer {
	return []*analysis.Analyzer{
		cannotfail.Analyzer,
		comment.Analyzer,
		ctxthread.Analyzer,
		decodeindex.Analyzer,
		dupl.Analyzer,
		emptyid.Analyzer,
		emptyskip.Analyzer,
		errorigin.Analyzer,
		errtemplate.Analyzer,
		errtext.Analyzer,
		fileplace.Analyzer,
		loopwait.Analyzer,
		narration.Analyzer,
		oneowner.Analyzer,
		only.Analyzer,
		selfassert.Analyzer,
		singletable.Analyzer,
		steer.Analyzer,
		testhelper.Analyzer,
		testsleep.Analyzer,
		vocab.Analyzer,
		xtestimport.Analyzer,
	}
}

// Checks maps each analyzer's name to its checks, the categories of its
// findings that a //gosloplint:ignore directive may name; nil for an
// analyzer of one check. It also names exp, the experimental commands of
// `gosloplint exp`, and layout, the checks of `gosloplint layout`, which no
// analyzer runs, so their directives are known and never judged stale by
// an analyzer.
func Checks() map[string][]string {
	out := map[string][]string{}
	for _, a := range Analyzers() {
		out[a.Name] = nil
	}
	out[cannotfail.Analyzer.Name] = slices.Clone(cannotfail.Checks)
	out[comment.Analyzer.Name] = slices.Clone(comment.Checks)
	out[ctxthread.Analyzer.Name] = slices.Clone(ctxthread.Checks)
	out[dupl.Analyzer.Name] = slices.Clone(dupl.Checks)
	out[emptyid.Analyzer.Name] = slices.Clone(emptyid.Checks)
	out[errtext.Analyzer.Name] = slices.Clone(errtext.Checks)
	out[fileplace.Analyzer.Name] = slices.Clone(fileplace.Rules)
	out[narration.Analyzer.Name] = slices.Clone(narration.Checks)
	out[steer.Analyzer.Name] = slices.Clone(steer.Checks)
	out[testsleep.Analyzer.Name] = slices.Clone(testsleep.Checks)
	out["exp"] = []string{"exports", "cohesion", "passthrough", "layer", "drift", "ambient", "gostray", "boolparam", "orphantodo", "testhook"}
	out["layout"] = []string{"oneimporter", "tinymodule", "stalereplace"}
	return out
}

// docs is the documentation `gosloplint explain` prints and each finding's
// URL points into.
//
//go:embed docs/analyzers/*.md docs/ignore.md docs/dupl-command.md docs/layout-command.md docs/exp-command.md
var docs embed.FS

// Docs returns the documentation embedded in the binary, at the paths it
// has in the repository: docs/analyzers/<analyzer>.md for each analyzer,
// and docs/ignore.md, docs/dupl-command.md, docs/layout-command.md and
// docs/exp-command.md.
func Docs() embed.FS {
	return docs
}

// Elsewhere maps an analyzer's name to those of its Checks that no
// analysis pass reports: dupl's cross, reported by `gosloplint dupl`, and
// errtext's dup, reported by `gosloplint errtext`.
func Elsewhere() map[string][]string {
	return map[string][]string{dupl.Analyzer.Name: {dupl.Cross}, errtext.Analyzer.Name: {errtext.Dup}}
}
