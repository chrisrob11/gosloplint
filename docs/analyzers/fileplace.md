# fileplace

Reports code in the wrong file, and file names and sizes that say nothing
about what the file holds: the layout generated code drifts into when each
change lands in whichever file was open.

Rules:

| rule | reports | default |
|---|---|---|
| `receiver` | a method in another type's file: a file named for a type it declares that has methods of its own, when the method's signature names no type of that file and its name no word of the file's name; and a test file adding a method to a non-test type | on |
| `testname` | a `_test.go` file named for no source file of its directory, no declaration of the package it tests and nothing it declares itself | on |
| `grabbag` | a file named `util`, `utils`, `helper(s)`, `common`, `misc`, `types`, `base`, `impl`, `manager`, `testutil(s)` or `testhelper(s)`, alone or as an underscore-separated part | on |
| `tiny` | a non-test file under 40 lines that declares no type, other than a file of blank imports, a command's own file, a file with its own test file, a member of a same-prefix family of files, or a file of related constants | on |
| `long` | a non-test file over 1500 lines | on |
| `typefile` | a type with methods declared in a file not named for it | off |
| `filename` | a non-test file named for nothing it declares | off |

```go
// Bad: shape.edge sits in perimeter.go, the file of type perimeter, and
// nothing in it says perimeter.
// perimeter.go
type perimeter int

func (p perimeter) double() perimeter { /* ... */ }

func (s *shape) edge() int { /* ... */ }

// Good: the method lives with its type, in shape.go, or in a file named
// for its concern (shape_edges.go, or edges.go holding no type of its own).
// Also good: a method whose signature names a type of the file, as
// Registry.Fate returning KeyFate does in keybind_report.go, or whose name
// holds a word of the file's name, as Daemon.verbTMLPatch does in
// tml_surface.go.
```

```text
Bad:  util.go, string_helpers.go, coverage_extra_test.go, twice.go (12 lines, one func)
Good: parse.go holding Parse, parse_test.go, parse_internal_test.go, doc.go
```

A file is named for a declaration when its name, lower-cased with its
underscores and any GOOS/GOARCH suffix (or `_unix`, `_other`) dropped, spells the declaration's
name or a run of its camelCase words, abbreviated or plural: `volatility.go`
holds `VolatilityOf`, `refs.go` `ReferencedColumns`, `txn.go`
`Transaction`. A file named for its package or directory is named for what
it holds, and so is `errors.go` holding errors.

Not reported: generated files and `doc.go`, under every rule. `receiver`:
a method in a file named for a concern rather than a type, a method of a
type whose files pass `long-lines` in `<type>_<concern>.go`, and methods
`export_test.go` adds, which is what it is for. Nor is a method whose
place a reader can deduce from the file, the way the standard library
splits a large type across files: one whose name names the file's type
(`DB.ListTasks` in `tasks.go` beside `Task`) or holds a word of three or
more letters of the file's name (`Daemon.verbTMLPatch` in
`tml_surface.go`, `OS.agentMailCopy` in `agent_mail_view.go`); one whose
parameters or results name any type the file declares (`DB.Save(t *Task)`,
`Registry.Fate(...) KeyFate` in `keybind_report.go` beside `KeyFate`); or
one that the file is named for
(`Store.BatchCloser` in `hook_batch_closer.go`); nor a method beside a type
with no methods of its own, a row or a config struct, which is data a
type's methods may sit next to. `testname`: `foo_test.go`
and `foo_<suffix>_test.go` for a source `foo.go`, with the suffixes
`internal`, `integration`, `external`, `bench`, `fuzz` and `example`;
`foo_<aspect>_test.go` for a source `foo.go` other than the one named for
the package (`root_special_unix_test.go` beside `root.go`); a
stem naming a declaration of the package (`newer_test.go` testing `Newer`);
a stem spelling a run of the words of a name the test file itself
declares, a test file named for the behaviour its tests exercise as
`net/http`'s are (`retries_test.go` holding `TestResponseRetryHeader`,
`acceptance_test.go` holding `TestAcceptanceReply`,
`slot_commit_boundary_test.go` holding `slotCommitBoundaryConn`);
the package's general test file, `<pkg>_test.go`, or one named for the
directory, alone or with one of those suffixes; `<pkg>_<x>_test.go` only
when `<x>` names a source file of the directory or a declaration of the
package, and in package `main` also a subcommand: a string `case` of a
switch on an argument (`os.Args[1]`, `args[0]`, `fs.Arg(0)`), or the first
word of the `Name` or `Use` of a composite literal of a type named
`Command` (urfave/cli, cobra); `example_test.go`, `example_*_test.go`,
`export_test.go`, `main_test.go` and `testmain_test.go`; a test named for
a kind of test that spans the package's files, `bench_test.go`,
`benchmark_test.go`, `fuzz_test.go`, `integration_test.go`, `e2e_test.go`
and `suite_test.go`; and every test file of a directory
with no non-test `.go` file, an integration suite named for what it
exercises. So `main_ask_test.go` passes in a
command with an `ask` subcommand or an `askCmd` function, and
`gadget_extra_test.go` names nothing. `grabbag`: a
part that names a type of the package (`types.go` holding `Types`), the
package's own name (`helpers.go` in package `helpers`), and a stem of two or
more parts that spells a declaration of the package under test, the word
then being a domain term (`helper_config.go` and `helper_config_test.go`
for `HelperConfig`, `base_repo.go` for `BaseRepoFunc`); a test file named
for a source file of its directory (`helper_test.go` beside `helper.go`,
`drive_import_common_test.go` beside `drive_import_common.go`), which is
that file's test; a test file of a directory with no non-test `.go` file,
whose helpers have no type to serve; and a `<domain>_types.go` file
declaring types and their methods alone (`runtime_types.go` holding a
package's response structs). `tiny`: a package's
only file; a file built for some platforms only: one with a
`//go:build` line or a GOOS/GOARCH, `_unix` or `_other` name suffix; a
file of nothing but blank imports (`import _ "image/png"`), which exists to
register what it imports; and a file declaring a command, a package-level
var or a function whose one result is of a type named `Command` (cobra,
urfave/cli, ffcli), which is a subcommand's own file as cobra lays them out;
a file with a test file of its own (`db_name.go` beside `db_name_test.go`),
which folding would orphan; a file of one declaration whose name's first
part two or more other source files share (`codemod_rename.go` among
`codemod_*.go`, `view_get.go` among `view_*.go`), one registration per
file; and a file of two or more constants and nothing else that share a
type or a first word (`action_paths.go` holding the paths a setup step
uses).

Scope: each rule reads one package pass. `testname` reads the names of the
non-test `.go` files in the package's directory from the directory itself,
so an external `foo_test` package, whose pass holds only its test files, is
checked against the source files beside it, and a file another platform's
build excludes still counts. The declarations it reads are those of the
package under test, which an external test package imports. A whole-file
finding is on the file's package clause.

Flags:

- `-fileplace.disable` (default empty): comma-separated rules not to run.
- `-fileplace.enable` (default empty): comma-separated off-by-default rules
  to run, `typefile` and `filename`.
- `-fileplace.tiny-lines` (default 0, meaning 40) and
  `-fileplace.long-lines` (default 0, meaning 1500): the sizes, in lines.
  `long-lines` is also the size of a type's files past which its methods may
  split into `<type>_<concern>.go`.
- `-fileplace.grab-bag` (default empty, meaning the list above):
  comma-separated file name parts, replacing the default list.
- `-fileplace.exempt` (default empty): comma-separated `rule=pattern`
  exemptions. A pattern matches a package's import path, `...` matching any
  string (`example.com/app/internal/scalar/...`), which covers its external
  test package too; or a file's base name, as a `path.Match` glob
  (`*_cases_test.go`).

In golangci-lint they are `fileplace.disable`, `fileplace.enable`,
`fileplace.tiny-lines`, `fileplace.long-lines`, `fileplace.grab-bag` and
`fileplace.exempt`, a map from rule to a list of patterns.

## How to fix

### `receiver`

Move the method into its type's file, or, once the type's
files pass `long-lines`, into a `<type>_<concern>.go` file. The message
names the file whose type the method sits beside, and says that neither
the method's signature nor its name names anything of that file.

```go
// Before: socks5.go, the file of socks5Server.
type socks5Server struct{ /* ... */ }

func (s *socks5Server) serve() { /* ... */ }

func (t *Traffic) StartSOCKS5(addr string) error { /* ... */ }

// After: socks5.go holds socks5Server and its methods; StartSOCKS5 moves
// to traffic.go, beside Traffic.
```

A test file adding a method to a package type: make it a function in the
test, `func remember(l *jepaLink, ...)`, or put it in `export_test.go`.

### `testname`

Name the file for the source file whose code it tests,
`foo_test.go` or `foo_internal_test.go`, or fold its tests into that file's
test.

```text
Before: extra_coverage_test.go, holding tests of parse.go
After:  parse_test.go (or parse_internal_test.go)
```

### `tiny`

Fold the file into the file of the type its code serves, or into
its only caller's file; a file holding only the package doc becomes
`doc.go`.

```text
Before: twice.go, 12 lines, one helper used by render.go
After:  the helper at the end of render.go
```

A tiny file that belongs where it is says so through its neighbours: a
test file of its own, a family of `<prefix>_*.go` files of one
registration each, or constants of one concern. Give it one of those
rather than an ignore when it is the layout you mean.

### `grabbag`

Move each declaration into the file of the type it serves, or of its only
caller, then delete the file. A name the package has no better word for
is a sign the declarations belong to different files.

```text
Before: util.go, holding parseSort (used by query.go) and retryDelay (used by client.go)
After:  parseSort at the end of query.go, retryDelay at the end of client.go
```

### `long`

Split the file: a file per type, or a `<type>_<concern>.go` file per
concern of a large type. Never raise `-fileplace.long-lines` to pass.

```text
Before: server.go, 2400 lines: Server, its routes, its middleware, its config
After:  server.go (Server), server_routes.go, server_middleware.go, config.go
```

### `typefile`

Move the type and its methods into the file named for it, which the
message names.

### `filename`

Rename the file for the type it declares, or move each declaration to the
file of the type it serves.

## When an ignore is right

"False positive" alone is not a reason: each rule names a layout a reader
has to search. An ignore is right when:

- a tool or framework fixes the file's name or its content, such as a
  generator's input or a file a build tag pairs with another;
- a project convention names test files by aspect across many packages
  (`spec_test.go` for a package's spec tests): exempt the pattern once with
  `-fileplace.exempt testname=spec_test.go` rather than file by file;
- a method must sit beside another type because a build constraint or an
  embedding requires it there (say which).
