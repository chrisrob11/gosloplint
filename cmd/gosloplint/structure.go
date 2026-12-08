package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"golang.org/x/tools/go/packages"

	"github.com/chrisrob11/gosloplint/internal/importgraph"
)

const structureUsage = `usage: gosloplint exp structure [flags] [packages]

Experimental: output and flags may change between minor versions.

Prints four structural reports on the packages named (default: every
package of the module holding the working directory), each a sorted table:

  unstable  a package of at least -unstable-min module imports more than
            -unstable-share of which are less stable than itself (higher
            I = Ce/(Ca+Ce)): Martin's Stable Dependencies Principle. Lists
            each such import with its I.
  hubs      a package whose Ca and Ce are both at or above the -hub-pct
            percentile of the module's packages, with its most imported
            importers and imports.
  types     strongly connected named types of one package, of at least
            -type-cycle members: an edge runs from a type to each type of
            its package in its fields, embedded types, element types and
            method parameters and results.
  files     strongly connected files of one package, of at least
            -file-cycle members: an edge runs from a file to each file
            declaring a symbol it uses.
  depth     statements over interface cost (exported funcs' and methods'
            parameters and results, exported types, vars, consts and
            exported struct fields), shallowest first, with how many of
            the package's exported funcs only pass their parameters on
            (exp cohesion's passthrough). A package with no interface has
            no depth and is listed last; main packages are left out.

Generated and test files are skipped. It is a report: there is no
baseline, and it exits 0 unless it fails. Flags:
`

// structureConfig is the thresholds of exp structure.
type structureConfig struct {
	unstableShare float64
	unstableMin   int
	hubPct        float64
	typeCycle     int
	fileCycle     int
}

// structureReport is the output of exp structure, each section sorted.
type structureReport struct {
	Unstable   []unstableRow `json:"unstable"`
	Hubs       []hubRow      `json:"hubs"`
	TypeCycles []cycleRow    `json:"type_cycles"`
	FileCycles []cycleRow    `json:"file_cycles"`
	Depth      []depthRow    `json:"depth"`
}

// unstableEdge is an import of a package less stable than its importer.
type unstableEdge struct {
	To string  `json:"to"`
	I  float64 `json:"i"`
}

// unstableRow is a package breaking the Stable Dependencies Principle:
// Unstable of its Imports module imports have a higher I than its own.
type unstableRow struct {
	Package  string         `json:"package"`
	I        float64        `json:"i"`
	Imports  int            `json:"imports"`
	Unstable []unstableEdge `json:"unstable"`
}

// hubRow is a package both much imported and importing much.
type hubRow struct {
	Package   string   `json:"package"`
	Ca        int      `json:"ca"`
	Ce        int      `json:"ce"`
	Importers []string `json:"top_importers"`
	Imports   []string `json:"top_imports"`
}

// cycleRow is one strongly connected component inside a package: type
// names, or file base names.
type cycleRow struct {
	Package string   `json:"package"`
	Members []string `json:"members"`
}

// depthRow is a package's implementation size over its interface cost;
// Depth is nil when Cost is 0. PassThrough of its Exported funcs and
// methods only pass their parameters on.
type depthRow struct {
	Package     string   `json:"package"`
	Statements  int      `json:"statements"`
	Cost        int      `json:"cost"`
	Depth       *float64 `json:"depth,omitempty"`
	Exported    int      `json:"exported_funcs"`
	PassThrough int      `json:"pass_throughs"`
}

// hubTop is how many importers and imports a hub row lists.
const hubTop = 3

// runStructure is `gosloplint exp structure`.
func runStructure(args []string, stdout, stderr io.Writer) int {
	fs, fail := subcommand("exp structure", structureUsage, stderr)
	tags := fs.String("tags", "", "build tags to load the module with, comma separated")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	cfg := structureConfig{}
	fs.Float64Var(&cfg.unstableShare, "unstable-share", 0.3, "report a package more than this share of whose module imports are less stable than itself")
	fs.IntVar(&cfg.unstableMin, "unstable-min", 3, "report an unstable dependency only in a package with at least this many module imports")
	fs.Float64Var(&cfg.hubPct, "hub-pct", 90, "report a hub at or above this percentile of the module's packages in both Ca and Ce")
	fs.IntVar(&cfg.typeCycle, "type-cycle", 3, "report a cycle of named types with at least this many members")
	fs.IntVar(&cfg.fileCycle, "file-cycle", 4, "report a cycle of files with at least this many members")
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
	mode := packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo
	pkgs, err := loadModule(mode, false, *tags)
	if err != nil {
		return fail(err)
	}
	rep := structure(pkgs, want, cfg)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return fail(err)
		}
		return 0
	}
	if _, err := io.WriteString(stdout, structureText(rep, cfg)); err != nil {
		return fail(err)
	}
	return 0
}

// structure is the report on the base packages of pkgs in want (all when
// nil); instability and the hub percentiles are over the whole module.
func structure(pkgs []*packages.Package, want map[string]bool, cfg structureConfig) structureReport {
	g := importgraph.New(pkgs)
	base := map[string]*packages.Package{}
	for _, p := range basePackages(pkgs, nil) {
		base[p.PkgPath] = p
	}
	ifaces := interfacesByMethod(base)
	rep := structureReport{
		Unstable: unstableDeps(g, want, cfg),
		Hubs:     hubs(g, want, cfg.hubPct),
	}
	for _, p := range basePackages(pkgs, want) {
		rep.TypeCycles = append(rep.TypeCycles, typeCycles(p, cfg.typeCycle)...)
		rep.FileCycles = append(rep.FileCycles, fileCycles(p, cfg.fileCycle)...)
		if p.Name != "main" {
			rep.Depth = append(rep.Depth, depth(p, ifaces))
		}
	}
	bySize := func(x, y cycleRow) int {
		return cmp.Or(cmp.Compare(len(y.Members), len(x.Members)), strings.Compare(x.Package, y.Package), strings.Compare(x.Members[0], y.Members[0]))
	}
	slices.SortFunc(rep.TypeCycles, bySize)
	slices.SortFunc(rep.FileCycles, bySize)
	slices.SortFunc(rep.Depth, func(x, y depthRow) int {
		if (x.Depth == nil) != (y.Depth == nil) {
			if x.Depth == nil {
				return 1
			}
			return -1
		}
		if x.Depth != nil {
			if c := cmp.Compare(*x.Depth, *y.Depth); c != 0 {
				return c
			}
		}
		return strings.Compare(x.Package, y.Package)
	})
	return rep
}

// instability is I = Ce/(Ca+Ce) of path. The only caller asks it of a package
// with an import or an importer, so Ca+Ce is never 0 there; it gives 0 then.
func instability(g *importgraph.Graph, path string) float64 {
	ca, _ := g.FanIn(path)
	ce := g.FanOut(path)
	if ca+ce == 0 {
		return 0
	}
	return float64(ce) / float64(ca+ce)
}

// unstableDeps is the packages in want whose share of less stable imports
// is above cfg.unstableShare, the largest share first.
func unstableDeps(g *importgraph.Graph, want map[string]bool, cfg structureConfig) []unstableRow {
	var rows []unstableRow
	for _, path := range g.Packages() {
		imports := g.Imports(path)
		if want != nil && !want[path] || len(imports) < cfg.unstableMin {
			continue
		}
		own := instability(g, path)
		r := unstableRow{Package: path, I: own, Imports: len(imports)}
		for _, to := range imports {
			if i := instability(g, to); i > own {
				r.Unstable = append(r.Unstable, unstableEdge{To: to, I: i})
			}
		}
		if float64(len(r.Unstable)) > cfg.unstableShare*float64(len(imports)) {
			slices.SortFunc(r.Unstable, func(x, y unstableEdge) int { return cmp.Or(cmp.Compare(y.I, x.I), strings.Compare(x.To, y.To)) })
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(x, y unstableRow) int {
		return cmp.Or(cmp.Compare(len(y.Unstable)*x.Imports, len(x.Unstable)*y.Imports), cmp.Compare(len(y.Unstable), len(x.Unstable)), strings.Compare(x.Package, y.Package))
	})
	return rows
}

// percentile is the nearest-rank pct-th percentile of values.
func percentile(values []int, pct float64) int {
	if len(values) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(values))
	rank := int(math.Ceil(pct / 100 * float64(len(s))))
	return s[min(max(rank, 1), len(s))-1]
}

// hubs is the packages in want whose Ca and Ce are both at or above the
// pct-th percentile of the module's, and above 0; the largest Ca+Ce first.
func hubs(g *importgraph.Graph, want map[string]bool, pct float64) []hubRow {
	paths := g.Packages()
	cas, ces := make([]int, len(paths)), make([]int, len(paths))
	for k, path := range paths {
		cas[k], _ = g.FanIn(path)
		ces[k] = g.FanOut(path)
	}
	caMin, ceMin := max(percentile(cas, pct), 1), max(percentile(ces, pct), 1)
	byCa := func(list []string) []string {
		slices.SortStableFunc(list, func(x, y string) int {
			cx, _ := g.FanIn(x)
			cy, _ := g.FanIn(y)
			return cmp.Compare(cy, cx)
		})
		return list[:min(len(list), hubTop)]
	}
	var rows []hubRow
	for k, path := range paths {
		if want != nil && !want[path] || cas[k] < caMin || ces[k] < ceMin {
			continue
		}
		rows = append(rows, hubRow{Package: path, Ca: cas[k], Ce: ces[k], Importers: byCa(g.Importers(path)), Imports: byCa(g.Imports(path))})
	}
	slices.SortFunc(rows, func(x, y hubRow) int {
		return cmp.Or(cmp.Compare(y.Ca+y.Ce, x.Ca+x.Ce), strings.Compare(x.Package, y.Package))
	})
	return rows
}

// typeCycles is the strongly connected components of p's named types of
// at least size members.
func typeCycles(p *packages.Package, size int) []cycleRow {
	declared := sourceFileNames(p)
	scope := p.Types.Scope()
	var nodes []*types.TypeName
	index := map[*types.TypeName]int{}
	for _, name := range scope.Names() {
		if tn, ok := scope.Lookup(name).(*types.TypeName); ok && !tn.IsAlias() && declared[p.Fset.Position(tn.Pos()).Filename] {
			index[tn] = len(nodes)
			nodes = append(nodes, tn)
		}
	}
	edges := make([][]int, len(nodes))
	for k, tn := range nodes {
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		seen := map[int]bool{}
		visit := func(n *types.TypeName) {
			if j, ok := index[n]; ok && !seen[j] {
				seen[j] = true
				edges[k] = append(edges[k], j)
			}
		}
		namedIn(named.Underlying(), visit)
		for m := range named.Methods() {
			namedIn(m.Type(), visit)
		}
	}
	var rows []cycleRow
	for _, comp := range components(edges) {
		if len(comp) >= size && len(comp) > 1 {
			r := cycleRow{Package: p.PkgPath}
			for _, k := range comp {
				r.Members = append(r.Members, nodes[k].Name())
			}
			slices.Sort(r.Members)
			rows = append(rows, r)
		}
	}
	return rows
}

// namedIn calls visit on each named type t is built from, without looking
// inside a named type: a struct's fields and embedded types, an
// interface's embedded types and method signatures, a signature's
// parameters and results, element, key and type argument types.
func namedIn(t types.Type, visit func(*types.TypeName)) {
	switch t := t.(type) {
	case *types.Named:
		visit(t.Origin().Obj())
		for arg := range t.TypeArgs().Types() {
			namedIn(arg, visit)
		}
	case *types.Alias:
		namedIn(types.Unalias(t), visit)
	case *types.Pointer:
		namedIn(t.Elem(), visit)
	case *types.Slice:
		namedIn(t.Elem(), visit)
	case *types.Array:
		namedIn(t.Elem(), visit)
	case *types.Chan:
		namedIn(t.Elem(), visit)
	case *types.Map:
		namedIn(t.Key(), visit)
		namedIn(t.Elem(), visit)
	case *types.Struct:
		for f := range t.Fields() {
			namedIn(f.Type(), visit)
		}
	case *types.Interface:
		for e := range t.EmbeddedTypes() {
			namedIn(e, visit)
		}
		for m := range t.ExplicitMethods() {
			namedIn(m.Type(), visit)
		}
	case *types.Signature:
		for v := range t.Params().Variables() {
			namedIn(v.Type(), visit)
		}
		for v := range t.Results().Variables() {
			namedIn(v.Type(), visit)
		}
	}
}

// fileCycles is the strongly connected components of p's source files of
// at least size members.
func fileCycles(p *packages.Package, size int) []cycleRow {
	files := sourceFiles(p)
	index := map[string]int{}
	for k, f := range files {
		index[p.Fset.Position(f.Pos()).Filename] = k
	}
	sets := make([]map[int]bool, len(files))
	for id, obj := range p.TypesInfo.Uses {
		if obj.Pkg() != p.Types {
			continue
		}
		from, ok := index[p.Fset.Position(id.Pos()).Filename]
		to, ok2 := index[p.Fset.Position(obj.Pos()).Filename]
		if !ok || !ok2 || from == to {
			continue
		}
		if sets[from] == nil {
			sets[from] = map[int]bool{}
		}
		sets[from][to] = true
	}
	edges := make([][]int, len(files))
	for k, set := range sets {
		edges[k] = slices.Sorted(maps.Keys(set))
	}
	var rows []cycleRow
	for _, comp := range components(edges) {
		if len(comp) >= size && len(comp) > 1 {
			r := cycleRow{Package: p.PkgPath}
			for _, k := range comp {
				r.Members = append(r.Members, filepath.Base(p.Fset.Position(files[k].Pos()).Filename))
			}
			slices.Sort(r.Members)
			rows = append(rows, r)
		}
	}
	return rows
}

// components is the strongly connected components of the graph whose node
// k has an edge to each of edges[k] (Tarjan).
func components(edges [][]int) [][]int {
	n := len(edges)
	order, low := make([]int, n), make([]int, n)
	onStack := make([]bool, n)
	for k := range order {
		order[k] = -1
	}
	var stack []int
	var out [][]int
	next := 0
	var visit func(v int)
	visit = func(v int) {
		order[v], low[v] = next, next
		next++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range edges[v] {
			switch {
			case order[w] < 0:
				visit(w)
				low[v] = min(low[v], low[w])
			case onStack[w]:
				low[v] = min(low[v], order[w])
			}
		}
		if low[v] != order[v] {
			return
		}
		var comp []int
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[w] = false
			comp = append(comp, w)
			if w == v {
				break
			}
		}
		out = append(out, comp)
	}
	for v := range n {
		if order[v] < 0 {
			visit(v)
		}
	}
	return out
}

// depth is p's depth row: its statements over its interface cost.
func depth(p *packages.Package, ifaces map[string][]foreignInterface) depthRow {
	r := depthRow{Package: p.PkgPath, Cost: interfaceCost(p)}
	for _, f := range sourceFiles(p) {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.BlockStmt, *ast.EmptyStmt:
			case ast.Stmt:
				r.Statements++
			}
			return true
		})
	}
	if r.Cost > 0 {
		d := float64(r.Statements) / float64(r.Cost)
		r.Depth = &d
	}
	_, r.Exported, r.PassThrough = passThroughs(p, directives(p), cohesionConfig{layerMin: math.MaxInt}, ifaces)
	return r
}

// sourceFileNames is the names of p's files sourceFiles keeps.
func sourceFileNames(p *packages.Package) map[string]bool {
	names := map[string]bool{}
	for _, f := range sourceFiles(p) {
		names[p.Fset.Position(f.Pos()).Filename] = true
	}
	return names
}

// interfaceCost is the parameters and results of p's exported funcs and
// of the exported methods of its exported types, plus its exported types,
// vars and consts and their exported struct fields. A declaration in a
// generated file is left out, as its statements are.
func interfaceCost(p *packages.Package) int {
	declared := sourceFileNames(p)
	cost := 0
	signature := func(sig *types.Signature) int { return sig.Params().Len() + sig.Results().Len() }
	scope := p.Types.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		if !obj.Exported() || !declared[p.Fset.Position(obj.Pos()).Filename] {
			continue
		}
		switch obj := obj.(type) {
		case *types.Var, *types.Const:
			cost++
		case *types.Func:
			cost += signature(obj.Signature())
		case *types.TypeName:
			cost++
			named, ok := obj.Type().(*types.Named)
			if !ok || obj.IsAlias() {
				continue
			}
			for m := range named.Methods() {
				if m.Exported() {
					cost += signature(m.Signature())
				}
			}
			switch u := named.Underlying().(type) {
			case *types.Struct:
				for f := range u.Fields() {
					if f.Exported() {
						cost++
					}
				}
			case *types.Interface:
				for m := range u.ExplicitMethods() {
					if m.Exported() {
						cost += signature(m.Signature())
					}
				}
			}
		}
	}
	return cost
}

// structureText is rep as a table per section, each under a heading
// naming its thresholds.
func structureText(rep structureReport, cfg structureConfig) string {
	var b strings.Builder
	section := func(title string, header string, rows func(w io.Writer)) {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## " + title + "\n")
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(w, header)
		rows(w)
		_ = w.Flush()
	}
	section(fmt.Sprintf("unstable dependencies (more than %.0f%% of at least %d module imports less stable)", cfg.unstableShare*100, cfg.unstableMin),
		"package\tI\tunstable\tless stable imports (I)", func(w io.Writer) {
			for _, r := range rep.Unstable {
				var edges []string
				for _, e := range r.Unstable {
					edges = append(edges, fmt.Sprintf("%s (%.2f)", e.To, e.I))
				}
				_, _ = fmt.Fprintf(w, "%s\t%.2f\t%d/%d\t%s\n", r.Package, r.I, len(r.Unstable), r.Imports, strings.Join(edges, ", "))
			}
		})
	section(fmt.Sprintf("hubs (Ca and Ce at or above p%g)", cfg.hubPct), "package\tCa\tCe\ttop importers\ttop imports", func(w io.Writer) {
		for _, r := range rep.Hubs {
			_, _ = fmt.Fprintf(w, "%s\t%d\t%d\t%s\t%s\n", r.Package, r.Ca, r.Ce, strings.Join(r.Importers, ","), strings.Join(r.Imports, ","))
		}
	})
	cycles := func(rows []cycleRow) func(w io.Writer) {
		return func(w io.Writer) {
			for _, r := range rows {
				_, _ = fmt.Fprintf(w, "%s\t%d\t%s\n", r.Package, len(r.Members), strings.Join(r.Members, " "))
			}
		}
	}
	section(fmt.Sprintf("type cycles (at least %d types)", cfg.typeCycle), "package\tsize\ttypes", cycles(rep.TypeCycles))
	section(fmt.Sprintf("file cycles (at least %d files)", cfg.fileCycle), "package\tsize\tfiles", cycles(rep.FileCycles))
	section("depth (statements / interface cost, shallowest first)", "package\tdepth\tstatements\tcost\tpass-throughs", func(w io.Writer) {
		for _, r := range rep.Depth {
			d := "-"
			if r.Depth != nil {
				d = fmt.Sprintf("%.2f", *r.Depth)
			}
			_, _ = fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d/%d\n", r.Package, d, r.Statements, r.Cost, r.PassThrough, r.Exported)
		}
	})
	return b.String()
}
