# Copies across packages: `gosloplint dupl`

Every analyzer reads one package at a time, so it fits the tools you
already run. One check cannot be: a copy that spans two packages. An
analysis pass sees one package, and facts flow only along import edges, so
two packages that do not import each other never meet. `gosloplint dupl` is
the one check that is not an analyzer: it loads the packages with
`go/packages` and runs the [dupl](analyzers/dupl.md) analyzer's clone detector over all
of them at once.

```sh
gosloplint dupl ./...
gosloplint dupl -tests -min-nodes 80 ./internal/...
```

It prints each finding as `file:line:col: message`, with paths relative to
the working directory, and exits 1 on findings, 0 when clean and 2 on an
error. It takes the dupl flags, unprefixed: `-min-nodes`, `-min-statements`,
`-tests` and `-exempt`. A copy within one package is reported both here and
by the dupl analyzer. The package patterns default to `./...`. It compares
code as the analyzer does, so what the analyzer leaves out (lists of one
function, runs of bare calls spelled differently, copies that differ in too
much for one function, forks of the standard library, and generated files) it
leaves out too. Like the analyzer it reads types: a package that does not
compile, or imports one that does not, is named and left out, the copies in
the others are still reported, and the exit code is 2.

Each copy is reported once, against the earliest copy before it in its own
package, else the earliest copy anywhere, so a copy within a package is
paired here as the analyzer pairs it. Each copy belongs to the package of its later copy, where it is reported. A
copy whose earlier copy is in another package is of the check `dupl:cross`;
one whose two copies share a package is the dupl analyzer's own, `dupl`.
`-baseline file` holds each package to the counts of both in a
[baseline](baseline.md) file, as the
analyzers do: nothing while a package has no more copies of a check than
its count, every one of them, noted, once it has more:

```sh
gosloplint baseline ./...                      # records dupl and dupl:cross
gosloplint dupl -baseline gosloplint-baseline.json ./...
```

A copy between two `_test.go` files of one package, read with `-tests`, is
of the check `dupl:test`, as the analyzer reports it.

## How to fix

A `dupl:cross` copy names the earlier copy's file and function, and where
the shared function can go without an import cycle: the package of the two
that the other already depends on, or, when neither imports the other, one both
already import or a new internal package for the concept the statements
share. A copy in a `_test.go` file needs a package of test helpers, since no
package can import a `_test.go` file. Call the function from both places,
passing what differs as parameters, and keep what the rest of the message
says a literal move would break (a `defer`, an early `return`, a value read
later): see [dupl](analyzers/dupl.md) for each part.

```go
// Before: handler/lark.go and handler/dingtalk.go each redeem a binding
// code with the same twenty lines.
// After: binding.Redeem(ctx, store, code) in internal/binding, called from both.
```

Two packages that must not depend on each other (two drivers kept apart,
a frozen copy of an old version) are a reason for
`//gosloplint:ignore dupl:cross <reason>`, given below.

`//gosloplint:ignore dupl:cross <reason>` at the later copy suppresses a
copy across packages. Plain `dupl` there suppresses it too, but the dupl
analyzer, which never sees that copy, then reports the directive as stale;
the analyzer accepts `dupl:cross` and never judges it, since no analysis
pass reports that check. A `dupl:cross` directive does not suppress a copy
within the package.

This command is not part of the golangci-lint plugin. golangci-lint runs a
plugin's analyzers one package at a time, the same limit an analysis pass
has, so the plugin's dupl sees only copies within a package; run
`gosloplint dupl` as its own step to gate the rest.
