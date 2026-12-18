# Suppressing one finding: `//gosloplint:ignore`

A finding that is wrong at one site is suppressed there with a directive,
and the reason is required:

```go
//gosloplint:ignore steer:returns-interface the plugin API takes a Handler
func handler() Handler { /* ... */ }

var userID string //gosloplint:ignore emptyid an empty ID is every user
```

The syntax is `//gosloplint:ignore <analyzer>[:<check>] <reason>`, with no
space after `//`. `<analyzer>` is an analyzer's name; `<check>`, for
cannotfail, comment, dupl, errtext, fileplace, narration and steer, narrows it to one of their checks (the
`analyzer:check` names of the [baseline](baseline.md);
dupl's one, `cross`, is the copies across packages that only `gosloplint dupl` reports,
and errtext's one, `dup`, the sentinel messages declared in two packages that only
`gosloplint errtext` reports),
and without it every check of the analyzer is suppressed. A directive
covers:

- its own line, so it can trail the code it is about;
- the line below it, so it can sit above a statement or a declaration;
- in a declaration's doc comment (a func, a `type`, `var` or `const`
  declaration, or one spec of a group), the whole declaration with its
  doc. gofmt moves a directive line to the end of a doc comment, so it
  always sits right above the declaration.

A finding on a file's package clause (fileplace, comment's density) takes
the directive on the line above `package`. A dupl finding is reported at
the later copy, so the directive goes there.

A directive that cannot be trusted is itself reported, with the prefix
`ignore:`, so suppressions do not rot silently:

- one with no reason, or with a reason that says nothing (see below),
  which then suppresses nothing;
- one naming no analyzer, an unknown analyzer, or a check its analyzer
  does not have;
- one that suppresses no finding (stale): delete it. Stale is judged
  against the configuration the run has: a directive for a check that is
  disabled, or for a finding that only another setting produces, is stale
  there. A directive for an analyzer that is not running is not judged.
  The one exception is `gosloplint layout -consumers`: a directive the run
  without `-consumers` needs is not stale with them.

Each analyzer reports the directives naming it; one naming no known
analyzer is reported by the first analyzer of the set, comment unless the
plugin disables it, so a run selecting analyzers by flag (`gosloplint
-steer`) without comment leaves those unreported. Directives in generated files are not read. `gosloplint
dupl` honours `dupl` and `dupl:cross` directives too, `gosloplint errtext`
honours `errtext` and `errtext:dup`, and the baseline
counts only the findings no directive suppresses. The experimental
[`gosloplint exp`](exp-command.md) checks honour `exp:exports`,
`exp:cohesion`, `exp:passthrough`, `exp:layer` and `exp:drift`; no analyzer
reports those checks, so their directives are never judged stale.
[`gosloplint layout`](layout-command.md) honours `layout`,
`layout:oneimporter`, `layout:tinymodule` and `layout:stalereplace`, read
from package doc comments and from `go.mod` files, where a directive above
the `module` line covers the module and one above a `replace` that replace;
it reports its own directives that have no reason, an unknown check or
nothing to suppress, with the prefix `ignore:`.

It is implemented once, as a wrapper around every analyzer's run, so it
works wherever gosloplint runs: the binary, `go vet -vettool`, and the
golangci-lint plugin. golangci-lint's own `//nolint:gosloplint` also works
in the plugin, but only there: `go vet` and the binary do not read it, it
needs no reason, and it suppresses every gosloplint analyzer at once.

Two other spellings are aliases: `//gosloplint:comment-ok
<reason>` inside a comment block exempts that block from comment's
`length` check, and `//gosloplint:dupl-ok <reason>` in a function's doc
comment leaves the function out of dupl's comparison entirely, on both
sides of a copy; emptyskip's `//emptyskip:ok <reason>` above a skip keeps a
test whose behaviour cannot be tested. A missing reason, or one that says
nothing (see below), exempts nothing: comment and emptyskip report it, and
dupl reports the copy. They are not reported when stale.

## The reason

The reason says why the code is right as it is, here: one of the cases the
analyzer's doc lists under "When an ignore is right", which `gosloplint
explain <analyzer>` prints. A reason that would fit any finding is treated
as no reason: the directive suppresses nothing and is reported. That is a
reason made only of phrases such as "false positive", "fp", "intentional",
"intended", "on purpose", "by design", "not applicable", "n/a", "ok",
"fine", "expected", "ignore", "todo", "wip", "legacy", "see above", "not a
bug" or "known", case and punctuation aside, with at most "this is", "it",
"the" or "here" between them. A reason with any other word passes. Of these, the first suppresses
nothing and the second suppresses the finding:

```text
//gosloplint:ignore emptyid false positive
//gosloplint:ignore emptyid an empty userID purges nothing, by design
```

When no listed case fits, fix the code instead; the finding's message says
how.

## Reviewing directives: `gosloplint ignores`

`gosloplint ignores [packages]` lists every directive in the packages
(default `./...`), their test files, files other platforms build, and their
`go.mod` files, with its position, what it names and its reason, the
`comment-ok`, `dupl-ok` and `emptyskip:ok` aliases included, so a reviewer can read what
was waved through in one place:

```text
$ gosloplint ignores ./...
store/session.go:85: //gosloplint:ignore emptyid an empty userID purges nothing, by design
store/session.go:96: //gosloplint:ignore emptyid false positive  [suppresses nothing: the reason says nothing]
go.mod:1: //gosloplint:ignore layout:tinymodule released on its own cadence
```

A directive with no reason, a reason that says nothing, or an unknown
analyzer or check is marked as suppressing nothing; a stale one is not,
since only a lint run can tell. With `-json` it prints a JSON array of
objects with `file`, `line`, `kind` (the directive without its slashes:
`gosloplint:ignore`, `gosloplint:comment-ok`, `gosloplint:dupl-ok` or
`emptyskip:ok`), `analyzer`, `check`, `reason`, `honoured` and `problem`. It exits 0, and 2 on an error.
