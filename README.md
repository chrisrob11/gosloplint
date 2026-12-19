# gosloplint

Go analyzers that catch AI slop: code that compiles, passes its tests and
reads as finished, while being wrong or doing nothing. A test whose whole
body is a skip, an assertion that compares a value to itself, a guard that
quietly returns when an ID it needs is missing. Each looks right in a diff,
so review lets it through, and there is more of it than a reviewer can read
closely. An analyzer reads every line on every run, and says what to write
instead.

```go
func (s *Store) DeleteSessions(ctx context.Context, userID string) error {
	if userID == "" {
		return nil
	}
	// ...
}
```

```text
$ gosloplint ./...
store.go:12:2: emptyid: guard on empty userID exits silently with a nil error, so a call that lost its ID reports success: read DeleteSessions's callers; if each must have one, return an error such as fmt.Errorf("DeleteSessions: empty userID"); if one may pass none (an optional flag, a field not set yet), an error would break it, so keep the guard and say in DeleteSessions's doc comment that an empty userID is a no-op
gosloplint: for how to fix a finding, and when an ignore is right, run "gosloplint explain <analyzer>[:<check>]" with the names its message starts with
```

Every check is a standard
[`go/analysis`](https://pkg.go.dev/golang.org/x/tools/go/analysis) Analyzer,
so it runs in the tools you already use: `go vet`, gopls, and golangci-lint.

## Install

```sh
go install github.com/chrisrob11/gosloplint/cmd/gosloplint@latest
```

## Quick start

Through `go vet`:

```sh
go vet -vettool=$(which gosloplint) ./...
```

The binary takes the standard analysis driver flags (`-help` lists them);
each analyzer's own flags are prefixed with its name:

```sh
gosloplint ./...
gosloplint -emptyskip ./...    # only the named analyzers
```

In golangci-lint, as a [module plugin](docs/golangci-lint.md): add a
`.custom-gcl.yml`, build `./custom-gcl` with `golangci-lint custom`, enable
`gosloplint` in `.golangci.yml`, and run `./custom-gcl run ./...`.

```yaml
# .custom-gcl.yml
version: v2.12.2
name: custom-gcl
plugins:
  - module: github.com/chrisrob11/gosloplint
    import: github.com/chrisrob11/gosloplint/plugin
    version: v0.14.0
```

```yaml
# .golangci.yml
version: "2"
linters:
  enable:
    - gosloplint
  settings:
    custom:
      gosloplint:
        type: module
        description: Reports AI slop that compiles and passes its tests.
```

[docs/golangci-lint.md](docs/golangci-lint.md) lists every setting.

## Analyzers

| analyzer | reports |
|---|---|
| [cannotfail](docs/analyzers/cannotfail.md) | tests that cannot fail: assertions their literals make pass, tests and subtests with no way to fail, error values never read |
| [comment](docs/analyzers/comment.md) | doc, field and inline comment blocks over a per-kind line limit, a long explanation in a function body with the fix that fits where it sits (extract the code, move it to the doc, trim it to the why, cut the history), runs of comments narrating each step, commented-out code (`dead-code`: delete it, git keeps it), and packages whose function bodies are past a comment-density ceiling; each finding says what to cut and what to keep |
| [ctxthread](docs/analyzers/ctxthread.md) | a `context.Context` made from nothing (naming the ctx, `cmd.Context()`, `t.Context()` or `context.WithoutCancel` to use) or kept in an exported type, or read and set outside a small accessor or with a basic-typed key; or, configured, another capability (a transaction) opened again where one was received |
| [decodeindex](docs/analyzers/decodeindex.md) | `tup[i]` on a decoded value whose guard exits silently, so a layout change skips every value |
| [dupl](docs/analyzers/dupl.md) | copied code within a package: statement runs of one shape, names and literal values aside, but not the lists of one function, thin wrappers of one shared helper, copies over two types or too far apart for one function, or a fork of the standard library; a copy between test files (`test`) is fixed by a table-driven test |
| [emptyid](docs/analyzers/emptyid.md) | a guard on an empty ID that turns it into success: a nil error, a permission granted (fail open), or a call that silently does nothing |
| [emptyskip](docs/analyzers/emptyskip.md) | a test or subtest whose whole body is a skip |
| [errorigin](docs/analyzers/errorigin.md) | opt-in: an error originated (`errors.New`, `fmt.Errorf` without `%w`, a new error type) outside the packages allowed to |
| [errtemplate](docs/analyzers/errtemplate.md) | opt-in: fields passed to a templated error constructor that do not match its template's placeholders |
| [errtext](docs/analyzers/errtext.md) | deciding on an error by its message text (`strings.Contains(err.Error(), "...")`, `==`, a switch), naming the sentinel to match with `errors.Is` (yours, an import's, or the standard library's `syscall.ECONNREFUSED`), the error type that carries it to match with `errors.As` (`*pflag.ValueRequiredError`), the producer in your module to give one, or the client predicate (`apierrors.IsNotFound`); a text nothing carries (`fragile`) belongs in one named helper; with `gosloplint errtext`, one sentinel message declared in two packages, naming the one to keep |
| [fileplace](docs/analyzers/fileplace.md) | code in the wrong file (a method nothing ties to the file it sits in), and file names and sizes that say nothing about what a file holds |
| [layout](docs/layout-command.md) | a command, `gosloplint layout`, not an analyzer: a package only one package of another module imports, a module of one package or a few lines versioned apart, a `go.mod` replace the go command ignores |
| [loopwait](docs/analyzers/loopwait.md) | a future created and waited on in the same loop iteration (N+1), directly or through a helper |
| [narration](docs/analyzers/narration.md) | comments that narrate how the code came to be, more than one warning marker in one declaration, a doc that restates its function's name, stand-ins ("for simplicity"), temporary code nothing tracks ("for now") and guesses ("should work") |
| [oneowner](docs/analyzers/oneowner.md) | opt-in: a decision (a switch or `==` on a type's constants, or on raw codes) made outside the package that owns it |
| [only](docs/analyzers/only.md) | a reference to a symbol from outside the directories its `//gosloplint:only` directive allows, and a `//gosloplint:confine` type in a signature outside its directories |
| [selfassert](docs/analyzers/selfassert.md) | a test assertion that compares a value to itself, so it passes whatever the code does |
| [singletable](docs/analyzers/singletable.md) | a test that loops over a table of one case |
| [steer](docs/analyzers/steer.md) | results typed `any` or an interface that hide a better type, a typed nil returned as an interface, an interface with one implementation, recursion with no depth bound, a second name for one function |
| [testhelper](docs/analyzers/testhelper.md) | a `must*` test helper over a function of the package under test whose error cases no test asserts |
| [testsleep](docs/analyzers/testsleep.md) | `time.Sleep` in a test file outside synctest and bounded polls: a retry loop with no deadline, a fixed wait for a goroutine, a wait before checking that nothing happened, a fake's latency or a deadline the test waits out, a clock tick between timestamps, pointing to a deadline, a channel, `synctest` or explicit times |
| [vocab](docs/analyzers/vocab.md) | identifiers, and with `scope` string literals and comments, that contain a banned word, or a retired word with its replacement |
| [xtestimport](docs/analyzers/xtestimport.md) | an external test package (`package foo_test`) that does not import `foo`, the package under test |

## Suppressing one finding

A finding that is wrong at one site is suppressed there, with a required
reason, on the finding's line or the line above it:

```go
//gosloplint:ignore steer:returns-interface the plugin API takes a Handler
func handler() Handler { /* ... */ }
```

The syntax is `//gosloplint:ignore <analyzer>[:<check>] <reason>`. It works
in the binary, `go vet -vettool` and the plugin. A directive with no reason,
a reason that would fit any finding ("false positive", "intentional", "by
design"), an unknown name, or no finding to suppress is itself reported.
[docs/ignore.md](docs/ignore.md) has the full rules.

## How to fix a finding

Every message names its fix. For more, `gosloplint explain` prints, from
the docs built into the binary, how to fix a finding of an analyzer or one
of its checks, with before/after code, and the few cases where an ignore is
right. A finding's message starts with the names it takes:

```sh
gosloplint explain                         # every analyzer and command, with its checks
gosloplint explain emptyid                 # how to fix its findings, and when an ignore is right
gosloplint explain ctxthread:struct-field  # one check
```

Each finding also carries the URL of that section of its doc, which gopls
shows beside it. `gosloplint ignores ./...` lists every
`//gosloplint:ignore`, `//gosloplint:comment-ok`, `//gosloplint:dupl-ok` and `//emptyskip:ok`
with its position and reason, marking those that suppress nothing, so a
reviewer can see what was waved through (`-json` for tooling).

## For AI agents

gosloplint is a set of guardrails: an agent that hits one fixes the code the
way the message says, rather than ignoring the finding.
[skills/gosloplint/SKILL.md](skills/gosloplint/SKILL.md) is an agent skill
that says how: run the lint, read each message and `gosloplint explain`,
fix, rerun until clean, ignore only for a listed reason, and never edit a
baseline or raise a limit to pass. Copy the `skills/gosloplint` directory
into your repository's `.claude/skills/`, or point to the file from
`AGENTS.md` or `CLAUDE.md`.

## Baselines

A baseline holds each package at the findings it has today, so a lint gates
only new ones:

```sh
gosloplint baseline ./...                      # writes gosloplint-baseline.json
gosloplint -baseline gosloplint-baseline.json ./...
```

It counts findings per package and check rather than naming them;
regenerate it after each fix to ratchet it down.
[docs/baseline.md](docs/baseline.md) covers the file and how it counts.

## Copies across packages

An analysis pass sees one package, so the dupl analyzer cannot see a copy
between two packages. `gosloplint dupl` loads them all at once and runs the
same clone detector:

```sh
gosloplint dupl ./...
gosloplint dupl -tests -min-nodes 80 ./internal/...
```

It exits 1 on findings, 0 when clean and 2 on an error. `-baseline file`
holds each package to its recorded `dupl:cross` count, which `gosloplint
baseline` writes. [docs/dupl-command.md](docs/dupl-command.md) has its flags,
output and the `dupl:cross` ignore directive.

The errtext analyzer's `dup` check is the same kind: one sentinel message
declared in two packages that need not import each other.
`gosloplint errtext ./...` reports it, and `-baseline` holds each package to
its `errtext:dup` count; see [docs/analyzers/errtext.md](docs/analyzers/errtext.md).

## Packages and modules that should not stand alone

`gosloplint layout` reads every module whose `go.mod` is at or below the
working directory, with the import graph across all of them, and reports
three layout faults:

```sh
gosloplint layout                         # every go.mod at or below here
gosloplint layout -consumers ../apps      # count the apps' imports too
```

- `oneimporter`: a package, neither `main` nor `internal`, whose only
  importer is one package of another module: fold it in, or make it
  internal there;
- `tinymodule`: a module of one package, or under `-min-lines` (1000)
  lines, that isolates no dependency: make it a package of a neighbouring
  module;
- `stalereplace`: a `replace` of a module outside the module graph, which
  the go command ignores.

`-consumers` names the modules of the apps using a library, whose imports
count as importers. It exits 1 on findings, 0 when clean and 2 on an
error; `-baseline` holds each package or module to its `layout:<check>`
counts, and the ignore directive goes in a package doc comment or a
`go.mod`. A directive is stale only if it would suppress nothing without
`-consumers` too, so a library's CI, which cannot see the apps, and a run
naming them can both be clean. [docs/layout-command.md](docs/layout-command.md) has the rules
and flags. Like `gosloplint dupl`, it is not part of the golangci-lint
plugin.

## Experimental (unstable)

`gosloplint exp` holds whole-module checks still being measured: their
output and flags may change between minor versions, and they are not in
the default analyzer set or the golangci-lint plugin.

```sh
gosloplint exp exports -rank ./internal/...   # exports no other package uses
gosloplint exp cohesion ./...                 # split types, pass-throughs, empty layers
gosloplint exp drift ./...                    # one job done two ways in a package
gosloplint exp distance                       # Martin's distance from the main sequence
gosloplint exp structure                      # unstable deps, hubs, type and file cycles, depth
gosloplint exp sloppy ./...                   # five sloppy-Go checks, below
gosloplint exp history                        # change coupling and churn from git history
golangci-lint run --output.text.print-issued-lines=false ./... | gosloplint exp rank
```

`exp exports` reports each exported func, type, var and const that no
other package of the module uses, resolving uses through the type checker,
so import aliases and dot imports count. A use from another package's test
counts (a testing seam) unless `-tests=false`. It skips `main` packages,
generated files, `//go:linkname` targets, types reached from a used symbol,
types satisfying another package's interface, and members of an enum whose
type other packages use. By default it reports only packages with an
`internal` path element; `-all` widens it. Each finding carries its
package's fan-in, how many module packages import it, at all and directly,
and `-rank` orders by it. `exp rank` puts the same fan-in on any linter's
`file:line:col: message` lines and sorts by it. A symbol used only through
`reflect` or a decoder is a known false positive. The ignore directive
(`exp:exports`) and the baseline (`gosloplint baseline -exp`) work on its
findings.

`exp cohesion` reports a type whose methods split into groups sharing no
field and no call (LCOM4), leaving out accessors, methods ignoring their
receiver and groups touching no field (`exp:cohesion`); a func that only
passes its parameters to another (`exp:passthrough`), except an exported
face of an unexported or standard func, a call on a held field or
variable, double dispatch, a build-tagged shim and an adapter implementing
an interface its type satisfies; and a package more than half
pass-throughs (`exp:layer`). `exp drift` reports a constant
`fmt.Errorf("...")` in a package that builds its other constant errors
with `errors.New`, and a sentinel's message built afresh, which
`errors.Is` cannot match (`exp:drift`); constructor and option drift were
measured under 80% precision and dropped. Both take the directive and the
baseline. `exp distance` prints each package's Ca, Ce, I, A and D, a report
with no baseline. Go declares interfaces at the consumer, so A is near 0
for most packages and the zone of pain is mostly concrete packages many
import, kept to those with `-pain-ca` importers; a package held from both
sides sits mid-table, visible only in its Ca and Ce.

`exp structure` prints five tables with no baseline: packages whose
imports are mostly less stable than themselves (Martin's Stable
Dependencies Principle), hubs with Ca and Ce both at the p90, strongly
connected named types (3 or more) and files (4 or more) inside one
package, and depth, statements over interface cost, shallowest first.
Depth is easy to game (split a func, merge two params) and measures
nothing on its own: a package of types or constants is shallow by
design. Read it beside the pass-through count in the same row, from
`exp cohesion`: a shallow package whose exported funcs mostly forward
their parameters is the strong signal.

`exp sloppy` runs five type-based checks, each reporting `path:line:col`
and each taking the directive (`exp:<check>`) and the baseline; `-checks`
picks some. (Its errtext check is now the errtext analyzer.) `ambient` reports `time.Now`, `time.Since`,
`time.Until` and top-level `math/rand` calls in a package that takes a
clock or random source elsewhere. `gostray` reports a goroutine sending
on an unbuffered channel its spawner made when a return leaves without
receiving. `boolparam` reports a func with two or more bool parameters
called with two or more `true`/`false` literals, or exported. `orphantodo`
reports a TODO, FIXME, XXX or HACK with no issue, URL or tracker ID.
`testhook` reports non-test code only tests use, and `...ForTest` hooks.

`exp history` reads the module's git history over `-since` (180 days),
merges and commits touching over `-max-packages` packages left out, and
prints package pairs that change together with neither importing the
other, nor testing with or generating it (hidden coupling), then each
package's churned lines and files over its size now (relative churn); a
report, as tables or `-json`. `-tests=false` drops most of its noise: a
feature paired with the test package that exercises it.
[docs/exp-command.md](docs/exp-command.md) has the rules and flags.

## Releases

Each `vX.Y.Z` tag publishes a
[GitHub release](https://github.com/chrisrob11/gosloplint/releases) with
`gosloplint` binaries for darwin and linux (amd64 and arm64), as tar.gz
archives with a `checksums.txt` and the docs, and a changelog.
`go install ...@latest` and the golangci-lint plugin's `version` take the
same tags.

## Development

```sh
make ci          # fmt-check, lint, tests with a coverage floor, build: what the ci job runs
make plugin-e2e  # golangci-lint with the plugin built in, checked against example/want.txt
```

[CONTRIBUTING.md](CONTRIBUTING.md) covers adding an analyzer, commits, pull
requests and releasing. Report a vulnerability privately as
[SECURITY.md](SECURITY.md) describes, not in an issue.

## License

MIT. See [LICENSE](LICENSE).
