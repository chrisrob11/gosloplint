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
