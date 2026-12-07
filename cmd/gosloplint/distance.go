package main

import (
	"cmp"
	"fmt"
	"go/types"
	"io"
	"math"
	"slices"
	"strings"
	"text/tabwriter"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

const distanceUsage = `usage: gosloplint exp distance [flags] [packages]

Experimental: output and flags may change between minor versions.

Prints Martin's distance from the main sequence for each package (default:
every package of the module holding the working directory), farthest
first: Ca and Ce, the module's packages importing it and imported by it;
instability I = Ce/(Ca+Ce); abstractness A, its exported interfaces over
its exported types; and D = |A + I - 1|. A package at least -zone from the
sequence is marked pain when below it (concrete and depended upon: every
change ripples) and imported by at least -pain-ca packages, and useless
when above it (abstract and depended on by nothing). Ties go to the most
imported. A package with no edges in the module has no I and is listed
last. It is a report, not a finding: there is no baseline, and it exits 0
unless it fails. Flags:
`

// distanceRow is one package's line of the distance report.
type distanceRow struct {
	path       string
	ca, ce     int
	i, a, d    float64
	isolated   bool
	zone       string
	interfaces int
	types      int
}

// runDistance is `gosloplint exp distance`.
func runDistance(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("exp distance", distanceUsage, stderr)
	tags := fs.String("tags", "", "build tags to load the module with, comma separated")
	zone := fs.Float64("zone", 0.7, "mark a package this far from the main sequence or farther")
	painCa := fs.Int("pain-ca", 3, "mark pain only in a package at least this many of the module's packages import")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var want map[string]bool
	if fs.NArg() > 0 {
		named, err := load(packages.NeedName, false, fs.Args())
		if err != nil {
			return fail(err)
		}
		want = map[string]bool{}
		for _, p := range named {
			want[p.PkgPath] = true
		}
	}
	pkgs, err := loadModule(packages.NeedName|packages.NeedFiles|packages.NeedImports|packages.NeedTypes, false, *tags)
	if err != nil {
		return fail(err)
	}
	rows := distances(pkgs, want, *zone, *painCa)
	if _, err := io.WriteString(stdout, distanceTable(rows)); err != nil {
		return fail(err)
	}
	return 0
}

// distances is the report's rows for the base packages of pkgs in want
// (all when nil), farthest from the main sequence first, then most
// imported; zone is the distance that marks one, and painCa the importers
// a package needs to be marked pain.
func distances(pkgs []*packages.Package, want map[string]bool, zone float64, painCa int) []distanceRow {
	g := importgraph.New(pkgs)
	var rows []distanceRow
	for _, p := range pkgs {
		if p.ID != p.PkgPath || p.Types == nil || want != nil && !want[p.PkgPath] {
			continue
		}
		r := distanceRow{path: p.PkgPath, ce: g.FanOut(p.PkgPath)}
		r.ca, _ = g.FanIn(p.PkgPath)
		r.interfaces, r.types = abstractness(p.Types)
		if r.types > 0 {
			r.a = float64(r.interfaces) / float64(r.types)
		}
		r.isolated = r.ca+r.ce == 0
		if !r.isolated {
			r.i = float64(r.ce) / float64(r.ca+r.ce)
			r.d = math.Abs(r.a + r.i - 1)
			switch {
			case r.d >= zone && r.a+r.i < 1:
				if r.ca >= painCa {
					r.zone = "pain"
				}
			case r.d >= zone:
				r.zone = "useless"
			}
		}
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(x, y distanceRow) int {
		if x.isolated != y.isolated {
			if x.isolated {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(y.d, x.d), cmp.Compare(y.ca, x.ca), strings.Compare(x.path, y.path))
	})
	return rows
}

// abstractness is how many of pkg's exported types are interfaces, and
// how many exported types it declares; an alias is not one.
func abstractness(pkg *types.Package) (interfaces, all int) {
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !tn.Exported() || tn.IsAlias() {
			continue
		}
		all++
		if types.IsInterface(tn.Type()) {
			interfaces++
		}
	}
	return interfaces, all
}

// distanceTable is rows as an aligned table under a header.
func distanceTable(rows []distanceRow) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "package\tCa\tCe\tI\tA\tD\tzone")
	for _, r := range rows {
		i, d := fmt.Sprintf("%.2f", r.i), fmt.Sprintf("%.2f", r.d)
		if r.isolated {
			i, d = "-", "-"
		}
		_, _ = fmt.Fprintf(w, "%s\t%d\t%d\t%s\t%.2f (%d/%d)\t%s\t%s\n", r.path, r.ca, r.ce, i, r.a, r.interfaces, r.types, d, r.zone)
	}
	_ = w.Flush()
	return b.String()
}
