package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"golang.org/x/tools/go/analysis"
)

// childEnv is set in the environment of the process that runs the
// analyzers for a parent that prints the footer.
const childEnv = "GOSLOPLINT_CHILD"

// footer is printed once after the findings of a run that had some, so an
// agent reading plain output learns where the guidance is without it
// repeating on every line.
const footer = `gosloplint: for how to fix a finding, and when an ignore is right, run "gosloplint explain <analyzer>[:<check>]" with the names its message starts with`

// findingsCode is the multichecker's exit code for a run that printed
// findings as text and failed nowhere.
const findingsCode = 3

// withFooter runs cmd, gosloplint's own command line in a child process,
// its errors passed on to stderr with the cause of an undefined name added,
// and prints footer there when it exits with findingsCode. multichecker.Main prints the findings and exits the process
// itself, so only a parent can write after them.
func withFooter(cmd *exec.Cmd, stderr io.Writer) int {
	cmd.Env = append(os.Environ(), childEnv+"=1")
	lines := &lineWriter{w: stderr, edit: explainUndefined}
	cmd.Stderr = lines
	err := cmd.Run()
	if ferr := lines.flush(); err == nil && ferr != nil {
		err = ferr
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case !errors.As(err, &exit):
		_, _ = fmt.Fprintf(stderr, "gosloplint: %v\n", err)
		return 1
	case exit.ExitCode() == findingsCode:
		_, _ = fmt.Fprintln(stderr, footer)
	case exit.ExitCode() < 0:
		return 1
	}
	return exit.ExitCode()
}

// named returns a copy of each analyzer whose findings start with its name,
// as golangci-lint prints them, while text reports that they print as text
// rather than JSON, which names the analyzer apart: the name is what
// `gosloplint explain` takes.
func named(analyzers []*analysis.Analyzer, text func() bool) []*analysis.Analyzer {
	out := make([]*analysis.Analyzer, len(analyzers))
	for i, a := range analyzers {
		w := *a
		w.Run = func(pass *analysis.Pass) (any, error) {
			if !text() {
				return a.Run(pass)
			}
			inner := *pass
			inner.Report = func(d analysis.Diagnostic) {
				d.Message = a.Name + ": " + d.Message
				pass.Report(d)
			}
			return a.Run(&inner)
		}
		out[i] = &w
	}
	return out
}
