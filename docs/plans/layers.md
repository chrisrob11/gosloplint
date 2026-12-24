# Plan: a `layers` analyzer

**Status:** on hold since 2026-12-24. Nothing here is built. This page records
the design, the experiments behind it and what is left to look at.

## Goal

Rigid constraints on how a module's packages may depend on each other, written
where a person or an LLM reads them before adding code. This matters most in a
new codebase, where the layers can be named before any package exists.

The work began as a search for metrics that detect tangled packages, on the
theory that LLM-written code has more of them. The experiments below did not
support that, so the plan is to enforce layers the authors declare.

## Proposed design

Each package names its layer in its own files. The order of the layers lives in
one central place.

```go
// Package billing prices an order and records the charge.
//
//gosloplint:layer service
//gosloplint:never internal/httpapi billing must not know how it is called
package billing
```

```yaml
layers:   # top to bottom; imports only point down
  - api:     decodes requests, holds no business rules
  - service: business rules, no SQL
  - store:   the only code that touches the database
  - leaf:    importable from anywhere
```

- **Membership is in the package**, so it is read with the code and moves with
  it, as the [`only`](../analyzers/only.md) directive does.
- **The order is in one place.** No single package shows the whole shape, and a
  numbered layer means nothing to a reader and forces renumbering.
- **A package with no layer is reported**, with a message that lists the layers
  and what each is for.
- **It can be an ordinary analyzer.** If every package has a layer, checking
  each direct import is enough, so it needs no whole-module command. A package
  fact can carry each dependency's layer.

The known weakness is that the label can be changed to silence a finding. That
is a one-line diff in review, moving a package up reports its importers in
lower layers, and CODEOWNERS can guard the central order.

## What gosloplint has today

| check | what it restricts or reports |
|---|---|
| `only`, `confine` | who may use one symbol, or name one type in a signature |
| `oneowner` | which package may make a decision |
| `layout` | packages and modules that should not stand alone |
| `exp structure`, `distance`, `cohesion`, `exports`, `history` | package metrics, unused exports and change coupling |

None enforces layers between packages.
[go-arch-lint](https://github.com/fe3dback/go-arch-lint) does, from a
hand-written YAML file of components and allowed dependencies;
[goda](https://github.com/loov/goda) queries the import graph.

## Experiments

All of these used throwaway prototypes that are not in this repository.

### Symbol-level checks

A graph of which declaration uses which symbol, with `golang.org/x/tools`
v0.54.0 as a well-designed control.

| idea | result |
|---|---|
| a function using only another package's symbols is misplaced | dropped: it fired on 2.3% of plain functions in x/tools, mostly normal helpers |
| an import kept for one or two symbols is sloppy | dropped: 7.4% of imports in x/tools, where small focused imports are good Go |
| unconnected groups in one package mean it should be split | noisy: 12 packages in x/tools |

### A compressed map

A module's relationships fit in a few dozen lines when the ordinary is hidden:
widely shared packages listed once, small edges as a count, and packages with
no heavy edges on one line. A full fact list with compact views over it (areas,
one package, one edge, a diff between commits) looked the most useful shape.

### Do LLM-heavy projects have worse architecture?

18 public codebases, with LLM use measured by commit trailers:

- **LLM-heavy, 48% to 87% of commits marked:** beads d021f43ba, gastown
  c781c120, ntm ef010f54, gosloplint 17987bd
- **Recent, 6% to 7% marked:** crush v1.2.0, gogcli 237e12f
- **2021-22 releases:** restic v0.13.1, hugo v0.98.0, caddy v2.5.1, prometheus
  v2.35.0, go-mysql-server v0.12.0, nomad v1.3.1, dgraph v21.12.0, terraform
  v1.2.0, goreleaser v1.9.0, boundary v0.8.0, waypoint v0.8.2, syft v0.46.0

| measure | LLM-heavy | 2021-22 | verdict |
|---|---|---|---|
| exported internal code only tests use | 0-5.6% | 0-15.7% | no separation |
| internal packages nothing imports | 0-9.6% | 0-9.5% | no separation |
| identical functions across packages, per 1,000 | 3.7-7.7 | 0.5-24.9 | no separation |
| pairs of areas that depend on each other | 0-3 | 0-9 | no separation |
| packages of three or more unrelated groups | 0-14% | 0-16% | no separation |

The theory is not supported by this sample. Its limits: the older projects are
well known and well kept, trailers are a rough measure, there are only four
LLM-heavy projects, and most findings were not checked by hand.

## When this resumes

1. Settle the open questions.
2. Build the analyzer: the `layer` and `never` directives, and the order as a
   setting.
3. Test it with planted violations: an upward import, a package with no layer,
   an unknown layer and a `never` entry that no longer matches anything.
4. Try it on a new codebase: write the layers first, point its `CLAUDE.md` at
   them, and see whether an LLM follows them.

### Open questions

- Where the order lives: the golangci-lint settings, a flag, or a file people
  and LLMs both read. golangci-lint's cache may miss a change to a separate
  file.
- Whether packages of one layer may import each other.
- Whether `never` covers indirect dependencies.
- How an existing codebase adopts it: a baseline, or unlabelled packages
  reported apart from bad imports.
- How test-only imports and `main` packages are treated.

## Future investigations

- **Architecture diff of a branch:** the dependencies, dead code and copies it
  adds. Replaying it over merged pull requests would show whether problems
  build up quickly, which a snapshot cannot.
- **The map as LLM context:** whether a short map in the prompt leads to better
  placed code.
- **Packages nothing imports:** 12 of the 15 projects with internal packages had
  none, so this could be strict. It must leave out test harnesses.
- **Areas that depend on each other:** only 6 of 18 projects had none, so this
  needs a baseline.
- **Identical functions in two packages:** compare with what `gosloplint dupl`
  reports at its defaults.
- **Coupling:** package pairs that share symbols nobody else uses and change
  together in git. Not measured across projects yet.

## Reading

- Ardan Labs on
  [packages that need to import each other](https://www.ardanlabs.com/blog/2017/02/design-philosophy-on-packaging.html)
- Dave Cheney on [`base`, `util` and `common`](https://dave.cheney.net/?p=3519)
- Alex Edwards on
  [too many small packages](https://alexedwards.net/blog/11-tips-for-structuring-your-go-projects)
