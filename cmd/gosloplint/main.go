// Command gosloplint runs every gosloplint analyzer. It is a standard
// multichecker, so it also works as `go vet -vettool=$(which gosloplint)`.
// A //gosloplint:ignore directive suppresses findings at one site. With
// -baseline, each analyzer is quiet for a package and check until its
// findings outnumber the baseline file's count.
//
// Four subcommands are not analyzers: `gosloplint dupl [packages]` reports
// code copied across packages, `gosloplint errtext [packages]` a sentinel
// message declared in two packages and `gosloplint layout [packages]`
// packages and modules that should not stand on their own, which a
// per-package analysis pass cannot see, and `gosloplint baseline
// [packages]` writes the baseline file.
// `gosloplint exp <command>` holds the experimental whole-module checks.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/chrisrob11/gosloplint"
	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/ignore"
)

func main() {
	analyzers := ignore.Wrap(gosloplint.Analyzers(), gosloplint.Checks(), gosloplint.Elsewhere())
	if !vetTool(os.Args[1:]) {
		if err := checkToolchain("."); err != nil {
			fmt.Fprintf(os.Stderr, "gosloplint: %v\n", err)
			os.Exit(2)
		}
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "dupl":
			os.Exit(runDupl(os.Args[2:], os.Stdout, os.Stderr))
		case "errtext":
			os.Exit(runErrtext(os.Args[2:], os.Stdout, os.Stderr))
		case layoutName:
			os.Exit(runLayout(os.Args[2:], os.Stdout, os.Stderr))
		case "baseline":
			os.Exit(runBaseline(analyzers, os.Args[2:], os.Stdout, os.Stderr))
		case "exp":
			os.Exit(runExp(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		}
	}
	path := flag.String("baseline", "", "a file written by gosloplint baseline: report a package's findings of a check only once they outnumber its count")
	multichecker.Main(baseline.Wrap(analyzers, func() (baseline.Counts, error) {
		if *path == "" {
			return nil, nil
		}
		return baseline.Read(*path)
	})...)
}

// subcommand returns the flag set of `gosloplint name`, printing usage and
// errors to stderr, and fail, which prints an error and returns exit code 2.
func subcommand(name, usage string, stderr io.Writer) (*flag.FlagSet, func(error) int) {
	fs := flag.NewFlagSet("gosloplint "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = io.WriteString(stderr, usage)
		fs.PrintDefaults()
	}
	return fs, func(err error) int {
		_, _ = fmt.Fprintf(stderr, "gosloplint %s: %v\n", name, err)
		return 2
	}
}
