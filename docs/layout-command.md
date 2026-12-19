# Packages and modules that should not stand alone: `gosloplint layout`

A package or a Go module costs something just by existing: an import path
to learn, an API to keep stable, and for a module a version to tag and
release, which every module depending on it then has to take. A package
only one other package uses, or a module of one small package, pays that
cost for nothing. No analysis pass can see it: it needs the import graph
across every module of a repository, and the importers in the apps that
use it. `gosloplint layout` reads all of that at once.

```sh
gosloplint layout
gosloplint layout -consumers ../apps ./...
gosloplint layout -modules sdk/go -min-lines 2000
```

It reads every module whose `go.mod` is at or below the working directory,
or below the `-modules` directories, skipping the directories the go
command skips in `./...` (`testdata`, `vendor`, names starting with `.` or
`_`) and `node_modules`, and any `go.mod` with no `module` line (an empty
one keeps its directory out of the module above it). With no `go.mod`
there, it reads the module holding the working directory. It loads each
module's packages with their tests, prints each finding as
`file:line:col: check: message`, with paths relative to the working
directory, and exits 1 on findings, 0 when clean and 2 on an error.

A module whose packages fail to load is left out with a warning on stderr,
so one broken module does not stop the run; when no scanned module loads,
that is an error. It could import packages of the modules its `go.mod`
requires, so `oneimporter` holds those modules' packages back rather than
count importers it cannot see; one whose `go.mod` cannot be read, or is
before go 1.17, holds back every package. A module that holds the skipped
one's directory is not reported as a `tinymodule`, as if it had loaded; a
skipped consumer's directory is not counted, as a consumer that loads is
not.

## Flags

| flag | default | meaning |
|---|---|---|
| `-modules dirs` | the working directory | the directories, comma separated, whose `go.mod` files at any depth are the modules scanned |
| `-consumers dirs` | none | directories of the modules that use the scanned ones (the apps consuming a library): their imports count as importers, and nothing of theirs is reported |
| `-min-lines n` | 1000 | `tinymodule` reports a module of several packages with fewer lines of non-test, non-generated Go than this |
| `-same-module` | false | `oneimporter` also reports a package whose only importer is in its own module |
| `-baseline file` | none | hold each package or module to its `layout:<check>` counts in a [baseline](baseline.md) file |

The package patterns (default: everything) limit what is reported, not
what is read: every module is still loaded to find importers. A pattern
starting with `.` or `/` is a directory, ending in `/...` for the
directories below it too (`./go/...`); any other is an import path pattern
(`github.com/acme/kit/...`). A module matches by its root directory or its
module path. A pattern matching nothing is an error.

## The checks

### `oneimporter`: a package of one importer in another module

A package, neither `main` nor `internal`, that exactly one package imports,
from its code or its tests, when that importer is a package of another
scanned module. The package is versioned and released with a module that
does not use it, so every change to it is a release of one module for the
sake of another. First ask who else imports it: the module is released, so
code in another repository may, and this scan cannot see it. If some does,
keep the package and name that code in its package doc ("also used by the
CLI repo"), which ends the finding. If none does, fold it into its
importer, or move it below the importer as `internal/`. A module whose path
names major version 2 or later (`go.etcd.io/etcd/pkg/v3`) has importers who
rely on it, so there the finding says to keep the package and to say in its
doc that it "is public API"; removing it is for the next major version. With `-same-module`, when only the importer's tests import
it, the finding says so and asks for it to move into those `_test.go`
files instead, since folding it into the importer would put test code in
its build. The finding is reported at the package clause of the file
holding the package doc comment (else of its first file).

Importers are counted across every build: a file the current platform
leaves out (`routes_linux.go` on macOS, a file behind a build tag) still
imports what it imports.

Not reported:

- a package with no importer, or two or more: an import from another
  package's test counts, since moving the package would break that test;
- a package of another module that only tests import here: it is that
  module's public API, tested here for its users (etcd's
  `client/v3/naming/resolver`), and moving it into a test deletes it;
- a package documented for users who import it: it has its own README,
  LICENSE or Example tests, or its module's README names it, by import path,
  in backquotes or in a call (`termconfig.Load`). A README that does not name
  it says nothing about it;
- the root package of a module released on its own (see
  `tinymodule` below), whose users are outside the repository;
- a package whose only importer is a consumer's: it is an entry point of
  the library, which the app uses;
- a package whose doc says code outside the repository uses it ("shared
  with Radar Hub", "also used by", "another repo", "downstream", "is public
  API"), and a
  test kit, a package named `*test` as `testing/fstest` is, whose
  conformance suite or fakes other modules' tests run: the scan cannot see
  those importers;
- a package of a fork (see `tinymodule` below);
- a package of generated files alone (etcd's `etcdserverpb/gw`): its
  generator places it beside its source, and would write it there again;
- a package whose only importer is in its own module, unless
  `-same-module`. A module's public sub-packages are often imported inside
  the repository by one package and outside it by apps: one analyzer per
  package behind an aggregator, a hooks API an engine calls and apps
  implement. A scan cannot tell those from a package that should be folded
  in unless it sees the apps, so the default leaves them alone;
  `-same-module` with `-consumers` naming every app is the way to check
  them.

Without `-consumers`, an importer outside the scanned modules is invisible:
a library package that one sibling module imports and apps import too is
reported. Name the apps' modules with `-consumers` to count them. Where a
run cannot see the apps (a library's CI without the apps' repository),
suppress the finding with a directive saying the apps import the package:
the run with `-consumers` does not report that directive as stale (see
[Suppressing a finding](#suppressing-a-finding)).

### `tinymodule`: a module with no reason to be versioned apart

A scanned module of one package, or of several with fewer than
`-min-lines` lines of non-test, non-generated Go in all, when another
module was scanned too. It is tagged, released and required on its own
while it could be a package of a neighbouring module; the finding names
one: the module whose directory holds it, else the one sharing the longest
directory prefix with it, the largest on a tie, and says that neighbour
already requires every module it requires when it requires any. It is
reported at the `module` line of its `go.mod`.

Not reported:

- a module whose path the go command cannot fetch, as nothing can depend
  on it by version: a first path element that is not a domain, or a domain
  reserved for examples and tests (`example.com`, `example.org`,
  `example.net`, and the `.example`, `.test`, `.invalid`, `.localhost`,
  `.local` and `.internal` names);
- a module with no package another module could import: commands and
  `internal` packages only, as an app's own module;
- a module that directly requires a module the neighbour it would join
  does not require, one of the same repository included (`ui/chart`
  requires `plot` and `ui` does not): merging would add that dependency to
  the neighbour's build, so keeping it out is a reason to stand apart;
- a fork: a module another scanned `go.mod` swaps in for upstream with a
  `replace` to its directory, whose owner (the host, and on GitHub, GitLab,
  Bitbucket or Codeberg the owner too) is no other scanned module's, as
  `third_party/clipboard` for `github.com/atotto/clipboard`. Its
  dependencies import it by the upstream path, so folding it into a module
  of the repository would break every one of them;
- a library released on its own: its directory has its own LICENSE or
  Example tests, or its path is not under the owner of the module it would
  join (a vanity path, as `tuios.dev/cellstr` beside
  `github.com/acme/tuios`). Its users are outside the repository, and
  folding it in would change its import path for them. A README alone does
  not show that;
- a module whose directory holds another scanned module: that is where its
  nested modules would go, not the one to move;
- a module scanned alone, with no neighbour to join.

### `stalereplace`: a replace the go command ignores

A `replace` in a scanned module's `go.mod` of a module outside its module
graph. The go command ignores such a replace; it is left from a module
that was removed or merged, and points at a path that may no longer exist.
Delete it.

A module the `go.mod` requires, directly or indirectly, or whose packages
a package of the module imports (from its code, its tests or a `tool`
directive), is in the graph. One it does not require can be too: a module
a dependency requires is in the graph, and a replace of it changes the
build though no package of it is built. For each replace left after the
first test, `gosloplint layout` lists the graph with
`go list -mod=readonly -m all`, which may need the module cache or the
network, as loading the packages does. A `go.mod` before `go 1.17` is left
alone: without module graph pruning its require list may omit modules its
imports need.

## Suppressing a finding

The [ignore directive](ignore.md) names the checks as `layout:<check>`,
and `layout` alone suppresses every check. Its placement follows what the
finding is about:

- **A package** (`oneimporter`): in the package doc comment of any of its
  files. gofmt moves a directive line to the end of a doc comment, right
  above `package`:

  ```go
  // Package verify checks the tokens the auth module issues.
  //
  //gosloplint:ignore layout:oneimporter the app imports it too, outside this repository
  package verify
  ```

- **A module** (`tinymodule`): in its `go.mod`, as a comment directly above
  the `module` line or ending it:

  ```
  //gosloplint:ignore layout:tinymodule released on its own cadence for the CLI
  module github.com/acme/kit/tiny
  ```

- **A replace** (`stalereplace`): in its `go.mod`, directly above the
  `replace` line or ending it; above a `replace (` block, it covers the
  whole block.

In a `go.mod`, as in Go source, a directive covers its own line and the
line below, and also the statement its comment is attached to: the line or
block directly below it, or the line it ends.

A layout directive that cannot be trusted is reported, as the check
`ignore`, so it does not rot: one with no reason, one naming a check layout
does not have, and one that suppresses nothing, judged against the run's
flags. `-consumers` is the exception: a directive is stale only when it
would suppress nothing in the same run without `-consumers` either. The
consumers are knowledge a run without them lacks, so they can make a
directive unneeded (the app's import makes two importers, and the finding
goes away) but never stale, and the run with them and the one without can
both be clean. A directive that suppresses nothing without them, like one
on a package two scanned packages import, is reported in both. A
directive above a package clause but apart from the package doc
comment (a file header) covers nothing and is reported as misplaced. Only package
doc comments and `go.mod` files are read: a layout directive elsewhere in a
Go file is not read, and the analyzers know the `layout` name, so they
neither report nor judge it.

## Baseline

`-baseline file` holds each package to its `layout:oneimporter` count, and
each module, by its module path, to its `layout:tinymodule` and
`layout:stalereplace` counts. [`gosloplint baseline`](baseline.md) records
them, reading the modules as `gosloplint layout` does from the working
directory, configured by the `-layout.` flags (`-layout.consumers`,
`-layout.min-lines`, ...):

```sh
gosloplint baseline -layout.consumers ../apps ./...
gosloplint layout -consumers ../apps -baseline gosloplint-baseline.json
```

## Not in the golangci-lint plugin

This command is not part of the golangci-lint plugin, for the reason
[`gosloplint dupl`](dupl-command.md) is not: golangci-lint runs a plugin's
analyzers one package at a time, and an analysis pass sees one package and
the facts of what it imports, never its importers, other modules or their
`go.mod` files. Run `gosloplint layout` as its own step.
