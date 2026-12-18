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
// `gosloplint explain [analyzer[:check]]` prints how to fix a finding and
// when an ignore is right, and `gosloplint ignores [packages]` lists the
// directives that suppress findings, for review.
//
// Run as a command rather than a vet tool, it runs the analyzers in a child
// process, so it can print one line after the findings saying how to get
// that guidance; each finding's message starts with its analyzer's name.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/chrisrob11/gosloplint"
	"github.com/chrisrob11/gosloplint/internal/baseline"
	"github.com/chrisrob11/gosloplint/internal/guide"
	"github.com/chrisrob11/gosloplint/internal/ignore"
)

const explainUsage = `usage: gosloplint explain [analyzer[:check]]

Prints, from the docs built into the binary, how to fix a finding of the
analyzer, or of one of its checks, and when an ignore is right. A finding's
message starts with its analyzer and, for an analyzer of several checks, its
check: "ctxthread: struct-field: ..." is gosloplint explain ctxthread:struct-field.
With no argument it lists the analyzers and commands, with their checks.
`

// runExplain is `gosloplint explain`.
func runExplain(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("explain", explainUsage, stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var err error
	switch fs.NArg() {
	case 0:
		err = guide.List(stdout)
	case 1:
		err = guide.Explain(stdout, fs.Arg(0))
	default:
		fs.Usage()
		return 2
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "explain" {
		os.Exit(runExplain(os.Args[2:], os.Stdout, os.Stderr))
	}
	analyzers := ignore.Wrap(gosloplint.Analyzers(), gosloplint.Checks(), gosloplint.Elsewhere())
	child := os.Getenv(childEnv) != ""
	if !vetTool(os.Args[1:]) && !child {
		if err := checkToolchain("."); err != nil {
			fmt.Fprintf(os.Stderr, "gosloplint: %v\n", err)
			os.Exit(2)
		}
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "ignores":
			os.Exit(runIgnores(os.Args[2:], os.Stdout, os.Stderr))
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
	if exe, err := os.Executable(); err == nil && !vetTool(os.Args[1:]) && !child {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		os.Exit(withFooter(cmd, os.Stderr))
	}
	path := flag.String("baseline", "", "a file written by gosloplint baseline: report a package's findings of a check only once they outnumber its count")
	multichecker.Main(named(baseline.Wrap(analyzers, func() (baseline.Counts, error) {
		if *path == "" {
			return nil, nil
		}
		return baseline.Read(*path)
	}), func() bool {
		f := flag.Lookup("json")
		return f == nil || f.Value.String() != "true"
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
