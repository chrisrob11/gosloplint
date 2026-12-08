# Experimental checks: `gosloplint exp`

`gosloplint exp` holds whole-module checks that are still being measured.
Their output and flags may change between minor versions. They are not
analyzers: they are not in the default set, `go vet -vettool` or the
golangci-lint plugin. Each loads the module holding the working directory
once, with its tests, through `go/packages`.

## `gosloplint exp exports`

```sh
gosloplint exp exports                     # every package with an internal element
gosloplint exp exports -rank ./internal/...
gosloplint exp exports -tests=false -all
```

Reports each exported func, type, var and const that no other package of
the module uses, as `file:line:col: message`, and exits 1 on findings, 0
when clean and 2 on an error. A method is covered by its receiver type.
Uses are resolved through the type checker, so a use through an import
alias or a dot import counts, and a different symbol of the same name does
not. The package patterns default to `./...`; the whole module is loaded
either way, to find the users.

Not reported:

- a symbol another package's test uses: it is a testing seam.
  `-tests=false` reports it too, worded apart (`is used outside its package
  only by tests`);
- a type reached from a used symbol: the types its signature, its exported
  fields and its methods mention;
- a type whose method set satisfies an interface declared in another
  package, or `error`;
- a const of an exported type of its own package while that type is used
  elsewhere: a member of an enum other packages use, as `Green` when
  another package uses `Red` of the same `Color`;
- a symbol named by a `//go:linkname`;
- anything in a `main` package or a generated file;
- by default, anything in a package whose path has no `internal` element,
  since users outside the module are invisible. `-all` reports those too.

Each finding ends with its package's fan-in, `(fan-in 12, 3 direct)`: how
many of the module's packages import it, at all and directly, from
production code. `-rank` orders the findings by it, the most depended upon
first. `-tags` sets the build tags the module is loaded with: a use in a
file the tags exclude is not seen.

Known gaps: a symbol used only by name, through `reflect`, `encoding/json`
or a plugin's settings decoder, is reported; suppress it with the
directive. The interface rule works on whole types, so an unused exported
type that happens to satisfy a foreign interface is not reported.

`//gosloplint:ignore exp:exports <reason>` on the declaration suppresses
one finding. `-baseline file` holds each package to its `exp:exports`
count, which `gosloplint baseline -exp` records (configured by the `-exp.`
flags, as `-exp.tests=false`). With a baseline the check is a ratchet: a
new export without an outside user fails, and the message says to unexport
it or add the caller in the same change.

## `gosloplint exp cohesion`

```sh
gosloplint exp cohesion ./internal/...
gosloplint exp cohesion -layer-share 0.6 -layer-min 6
```

Three checks, each with its own `exp:<check>` name for the directive and
the baseline. It takes `-rank`, `-baseline` and `-tags` as `exp exports`
does, prints findings in the same form with their package's fan-in, and
exits 1 on findings, 0 when clean and 2 on an error. Generated and test
files are skipped.

`exp:cohesion` reports a type whose methods fall into groups that share no
field and never call each other: LCOM4, the connected components of the
graph whose nodes are the type's methods and fields, with an edge from a
method to each field it touches and each method of the type it calls. A
use of the whole receiver (`*r`, passing `r` on) touches every field. The
finding lists the groups, `{A, B} {C, D}`, and says to split the type.
Left out, so that a type is not split on noise:

- a method touching nothing of its receiver;
- a group touching no field (methods that only call each other);
- a group of one-statement accessors, `return r.f` or `r.f = v`: a getter
  or setter is no second responsibility;
- a generated type;
- a type with fewer than two groups of `-group-min` methods (default 2).

`exp:passthrough` reports a func or method whose body is one call that
passes each of its parameters, unchanged and once, to a declared function
and returns its results (or a call with no results): `func f(a, b T) U {
return g(b, a) }`. Reordering counts; a changed, dropped, repeated or
computed argument does not. Not reported:

- an exported func over an unexported one or one of the standard library:
  the export names a job its callers need not know who does;
- a call on a value the func holds rather than receives: a field, an
  embedded field or a package variable (`r.store.Get(k)`, `def.Get(k)`),
  since its callers cannot reach the value;
- a call passing the receiver on as an argument (double dispatch);
- a func in a file with a `//go:build` line: a platform shim;
- an adapter: a method implementing a method of an interface its type
  satisfies, forwarding to something other than a method of its own type.

`exp:layer` reports a package where more than `-layer-share` (default 0.5)
of its exported funcs are pass-throughs, with at least `-layer-min`
(default 4) exported funcs: a layer that adds nothing. It is reported at
the package clause of the file holding the package doc.

Known gaps: a composition root (a type wiring several services together)
and a set of parallel registries kept in one type form honest LCOM4 groups
and are reported; suppress them with the directive. A func named for a
spec or an API that wraps another non-standard func is a pass-through by
shape.

## `gosloplint exp drift`

```sh
gosloplint exp drift ./...
gosloplint exp drift -drift-share 0.1 -drift-min 10
```

Reports code doing one job in a different form from the rest of its
package, as `exp:drift`, in the same output and exit codes as `exp
cohesion`. Two cases:

- constant errors: a `fmt.Errorf("...")` with one argument and no verb,
  inside a func, in a package building its other constant errors with
  `errors.New`, when the `fmt.Errorf` sites are under `-drift-share`
  (default 0.2) of at least `-drift-min` (default 5) constant errors. The
  other way round is not reported: `errors.New` is the form for a
  constant message.
- sentinels: a constant error built afresh with the message of a
  package-level `var` the package declares (`errors.New("gone")` beside
  `var ErrGone = errors.New("gone")`): `errors.Is` cannot match it.

Cases measured and dropped, because they were under 80% precision: an
`errors.New` minority (recommending `fmt.Errorf`) and constructors
(`NewX(...)` against `&X{...}`). Option funcs against a config struct and
custom error types were not built.

## `gosloplint exp sloppy`

```sh
gosloplint exp sloppy ./...
gosloplint exp sloppy -checks errtext,gostray ./internal/...
```

Six checks, each type-based, each reported as `path:line:col: message`
under `exp:<check>`, with the same exit codes as `exp cohesion`.
Generated files are skipped; test files are skipped except by
`orphantodo` and, with `-errtext-tests`, `errtext`. `-checks` picks
some.

- `errtext`: an error's text matched: `err.Error()` (or a local holding
  it) given to `strings.Contains`, `HasPrefix`, `HasSuffix`, `EqualFold`,
  `Index`, `LastIndex` or `Compare`, compared with `==` or `!=`, switched
  on, or matched by a regexp. An `Error` or `String` method, text matched
  against a parameter of its func (an assertion helper), and a comparison
  with `""` are left alone.
- `ambient`: `time.Now`, `time.Since`, `time.Until` or a top-level
  `math/rand` func called in a package that takes a clock (a
  `func() time.Time` or a type with a `Now` method) or a random source as
  a parameter, field or variable elsewhere. A stopwatch read only by
  `time.Since`, a clock read as a seed, a `Now` method and a default
  clock literal are the clock itself, not a bypass. `-ambient-pkgs`
  names packages reported in full; `-ambient-all` reports every package.
- `gostray`: a goroutine sending on an unbuffered channel its spawner
  made, when a return of the spawner (or falling off its end) leaves
  without receiving from it. A channel passed on, received in a `select`
  or ranged over counts as received; `panic` and `os.Exit` are not
  returns.
- `boolparam`: a func of the module with two or more bool parameters
  (not a named bool type) that is exported, or that a call (test calls
  count) passes two or more `true`/`false` literals, reported at the
  declaration with how many calls do. A method implementing an interface
  is left alone.
- `orphantodo`: a `TODO`, `FIXME`, `XXX` or `HACK` comment opening a
  comment line, whose note (with its continuation lines) cites no issue
  `#123`, no URL and no match of `-todo-ref` (default
  `\b[A-Z][A-Z0-9]+-[0-9]+\b`, a tracker ID). An owner tag `TODO(name)`
  is not a reference.
- `testhook`: a func, method, var, const or type of non-test code that
  only tests use, or a func, method or var named `...ForTest`,
  `...ForTests` or `...ForTesting`. Exported symbols are reported only in
  a `main` package unless `-testhook-all`. Left alone: test-support
  packages (imported by other packages' tests and by no
  non-test code but their own), methods satisfying an
  interface (promoted ones too), `//go:linkname` and cgo `//export`
  funcs, symbols used from files of another GOOS or build tag, `Example`
  funcs' uses (documentation), and members of an enum block.

## `gosloplint exp distance`

```sh
gosloplint exp distance
gosloplint exp distance -zone 0.5 -pain-ca 5 ./internal/...
```

Prints Martin's distance from the main sequence for each package, farthest
first, as a table: Ca and Ce (the module's packages importing it and
imported by it), instability `I = Ce/(Ca+Ce)`, abstractness `A`, its
exported interfaces over its exported types (with the counts), and
`D = |A + I - 1|`. A package at least `-zone` (default 0.7) from the
sequence is marked `pain` when below it (concrete and depended upon) and
imported by at least `-pain-ca` (default 3) packages, and `useless` when
above it. Ties go to the most imported; a package with no edges has no I
and is listed last. It is a report: there are no findings, no baseline,
and it exits 0 unless it fails.

Read it with care. Go declares interfaces where they are consumed, so a
well-layered provider package has A near 0 and lands in the zone of pain
when many packages import it; `-pain-ca` keeps the leaves imported once
out of it, and what is left is the concrete packages much of the module
depends on, where a change ripples furthest. D cannot see a package held
from both sides, imported by many and importing many: its I is near 0.5
and its D mid-table. The Ca and Ce columns show that one: both high.

## `gosloplint exp structure`

```sh
gosloplint exp structure
gosloplint exp structure -json -hub-pct 80 ./internal/...
```

Prints five tables over the module's packages (or those named); `-json`
prints the same as one object. It is a report: no findings, no baseline,
and it exits 0 unless it fails. Test and generated files are skipped.

- **unstable**: a package with at least `-unstable-min` (default 3) module
  imports, more than `-unstable-share` (default 0.3) of which have a
  higher instability `I = Ce/(Ca+Ce)` than its own. Each such edge is
  listed with both I values. This is Martin's Stable Dependencies
  Principle: a package others lean on should not lean on packages that
  change more readily than it does.
- **hubs**: a package whose Ca and Ce are both at or above the
  `-hub-pct` (default 90) nearest-rank percentile of the module's
  packages, and at least 1, with its three most imported importers and
  imports. A hub is held from both sides, the package `exp distance`
  puts mid-table.
- **types**: the strongly connected named types of one package with at
  least `-type-cycle` (default 3) members. An edge runs from a type to
  each type of the same package in its underlying type (fields,
  embedded types, elements, keys, func signatures) and in its methods'
  parameters and results. A pair is left out: a node and its list.
- **files**: the strongly connected files of one package with at least
  `-file-cycle` (default 4) members, an edge running from a file to
  each file declaring a symbol it uses.
- **depth**: statements over interface cost, shallowest first.
  Statements are the non-test statements, blocks not counted. Interface
  cost is, over the exported funcs and methods, their parameters plus
  results, plus 1 for each exported type, var and const, plus each
  exported struct field and each exported interface method's
  parameters and results. A package with no interface is listed last
  with no depth; main packages are left out. The row also carries how
  many of the package's exported funcs and methods are pass-throughs,
  as `exp cohesion` defines them.

Depth is Ousterhout's deep-versus-shallow module put as a number, and
the number is weak. It is easy to game: splitting a func adds
statements to no one's benefit and folding params into a struct cuts
the cost without changing the interface. It measures nothing on its
own: a package of types, errors or constants is shallow by design, and
a large private engine behind one func is deep whether or not it is
good. Use it beside the pass-through column: a shallow package whose
exported funcs mostly forward to another is a layer adding interface
without hiding anything, which is the signal worth acting on.

## `gosloplint exp history`

```sh
gosloplint exp history
gosloplint exp history -since 2024-01-01 -rev main -tests=false -json
```

Reads the git history of the module holding the working directory, merges
left out, over a window (`-since`, default `180 days ago`, in any form
git's `--since` takes) at `-rev` (default `HEAD`), and maps each changed
`.go` file to its package as the module loads now. Generated files,
testdata, other files and files of no package are left out, and a commit
touching more than `-max-packages` (default 15) packages is counted as
skipped and read no further: a sweep across the module says nothing about
any one pair. Test files count unless `-tests=false`; a test file gated by
a build tag is seen only with that tag in `-tags`. It prints two tables,
or with `-json` one object holding both. It is a report: there is no
baseline, and it exits 0 unless it fails.

**Change coupling.** For each package pair, the commits changing both
(support) and the confidence each way, `P(B changes | A changes)`. A pair
with at least `-min-support` (default 5) commits and a confidence of at
least `-min-confidence` (default 0.5) either way is labelled by how the
two are linked:

| label | link |
|---|---|
| `direct` | one imports the other |
| `indirect` | one reaches the other through a chain of imports |
| `test` | a test of one, in its package or its external test package, imports the other |
| `generates` | a generated file of one names the other, a module package, after `Code generated by` |
| (none) | hidden coupling |

Hidden pairs print first, sorted by support times the larger confidence;
the linked pairs follow as a table half as long (`-top`, default 20).

**Relative churn.** For each package changed in the window, its churned
lines (added plus deleted) over its lines now (M1) and its files changed
that still exist over its files now (M2), after Nagappan and Ball's
relative code churn measures; a package's size counts the same files its
churn does. Sorted by M1, then M2.

Read it with care. The most common hidden pair that is not a design
problem is a feature and the test-only package that exercises it end to
end: they change together and nothing imports the feature from a test
file. `-tests=false` reads production files only and drops those pairs,
at the cost of the ones a shared fixture explains. A plan carried out
across packages, such as one feature deleted in slices, couples its
packages for its length; a longer `-since` dilutes it.

## `gosloplint exp rank`

```sh
golangci-lint run --output.text.print-issued-lines=false ./... | gosloplint exp rank
go vet ./... 2>&1 | gosloplint exp rank -tags integration
```

Reads `file:line[:col]: message` lines on stdin, the format of `go vet`,
gosloplint and golangci-lint's text output, and prints each prefixed with
its package's fan-in, `fan-in 12 (3 direct)`, the most depended upon first.
A finding in a file of no package of the module prints after them with
`fan-in ?`; any other line, such as a summary, prints last, as it came.
File paths are relative to the working directory. It exits 0, or 2 on an
error.
