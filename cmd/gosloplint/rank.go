package main

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

const rankUsage = `usage: gosloplint exp rank [flags] < findings

Experimental: output and flags may change between minor versions.

Reads file:line[:col]: message lines on stdin, the format of go vet,
gosloplint and golangci-lint's text output, and prints each prefixed with
the fan-in of the package holding its file: how many of the module's
packages import it, at all and directly. The most depended upon print first;
a line whose file is in no package of the module prints after them with
"fan-in ?", and any other line, such as a summary, last, as it came. File
paths are relative to the working directory, as the linter printed them.
It exits 0, or 2 on an error. Flags:
`

// findingLine matches a finding's file:line: or file:line:col: start.
var findingLine = regexp.MustCompile(`^(.+?):\d+(?::\d+)?: `)

// runRank is `gosloplint exp rank`.
func runRank(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs, fail := subcommand("exp rank", rankUsage, stderr)
	tags := fs.String("tags", "", "build tags to load the module with, comma separated")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		return fail(fmt.Errorf("takes no arguments, read findings on stdin: %s", strings.Join(fs.Args(), " ")))
	}
	pkgs, err := loadModule(packages.NeedName|packages.NeedFiles|packages.NeedImports, true, *tags)
	if err != nil {
		return fail(err)
	}
	out, err := rank(importgraph.New(pkgs), stdin)
	if err != nil {
		return fail(err)
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		return fail(err)
	}
	return 0
}

// ranked is one finding line and its package's fan-in; known is false when
// its file is in no package of the module.
type ranked struct {
	line               string
	known              bool
	direct, transitive int
}

// rank is the lines of in, each finding prefixed with its fan-in in g and
// ordered by it, the rest after them.
func rank(g *importgraph.Graph, in io.Reader) (string, error) {
	var found []ranked
	var rest []string
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		m := findingLine.FindStringSubmatch(line)
		if m == nil {
			rest = append(rest, line)
			continue
		}
		r := ranked{line: line}
		var pkg string
		if pkg, r.known = g.PackageOf(m[1]); r.known {
			r.direct, r.transitive = g.FanIn(pkg)
		}
		found = append(found, r)
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	slices.SortStableFunc(found, func(a, b ranked) int {
		if a.known != b.known {
			if a.known {
				return -1
			}
			return 1
		}
		return cmp.Or(b.transitive-a.transitive, b.direct-a.direct)
	})
	var b strings.Builder
	for _, r := range found {
		if r.known {
			fmt.Fprintf(&b, "fan-in %d (%d direct) %s\n", r.transitive, r.direct, r.line)
		} else {
			fmt.Fprintf(&b, "fan-in ? %s\n", r.line)
		}
	}
	for _, line := range rest {
		b.WriteString(line + "\n")
	}
	return b.String(), nil
}
