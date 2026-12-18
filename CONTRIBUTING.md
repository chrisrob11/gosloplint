# Contributing

Thanks for helping with gosloplint.

## Build and test

```sh
mise install     # the Go version this repo pins
make ci          # fmt-check, lint, slop-check, tests with a coverage floor, build: exactly what the ci job runs
make plugin-e2e  # builds golangci-lint with the plugin and checks its findings on example/
```

`make ci` must pass before you push. `make slop-check` runs gosloplint on its own code, held to
`gosloplint-baseline.json`: fix a new finding, or suppress it with a reasoned
`//gosloplint:ignore`; rewrite the baseline (`make slop-baseline`) only to accept one. `make plugin-e2e` needs the network (it clones
golangci-lint), so it is a separate CI job; run it when you change an analyzer's findings,
`plugin/` or `example/`.

## Adding an analyzer

Each analyzer is a standard [`go/analysis`](https://pkg.go.dev/golang.org/x/tools/go/analysis)
Analyzer in its own top-level package named for it (`emptyskip/`, `vocab/`, ...):

1. **The package.** Export `Analyzer` with a `Name` equal to the package name, a `Doc` that starts
   with `<name>:`, and a `URL` of `https://github.com/chrisrob11/gosloplint#<name>`
   (`gosloplint_test.go` checks all three). The package comment says what is reported and what is
   deliberately not reported. Every finding can be suppressed with `//gosloplint:ignore`, which
   wraps each analyzer's run (`internal/ignore`); an analyzer of several checks sets each
   finding's `Category` to its check and lists its checks in `Checks()` in `gosloplint.go`, so a
   directive can name one.
   Every message names a concrete fix, the code to write instead ("use t.Context(), which is
   cancelled when the test ends", not "pass a context"); a check whose cases need different fixes
   splits them into categories, each with its own message.
2. **Tests.** Use `analysistest` against `testdata/src/<pkg>`, with a `// want` comment on every
   line that should be reported, and cases for what must not be.
3. **Registration.** Add it to `Analyzers()` in `gosloplint.go`, and to the plugin in `plugin/`
   (its settings, if it has flags, and the analyzer lists in `plugin/plugin_test.go`).
4. **Docs and the example.** Add a page `docs/analyzers/<name>.md`, with its flags and their
   golangci-lint settings, a row in the README's analyzer table, its settings in the snippet in
   `docs/golangci-lint.md`, and a case in `example/` with its finding in `example/want.txt`.
   The page needs a `## How to fix` section, with a `` ### `<check>` `` subsection and
   before/after code for each check in `Checks()`, and a `## When an ignore is right` section
   listing the few legitimate reasons ("false positive" alone is not one). `gosloplint explain`
   prints these sections and each finding's URL points into them; `internal/guide`'s
   `TestEveryAnalyzerHasGuidance` and `TestEveryCheckHasItsOwnSection` fail without them.
   Each check also needs a one-line summary of what it reports, which `explain <name>:<check>`
   prints first: a bullet `` - `<check>`: what it reports. `` in the page's list of checks (or a
   table row, or a colon after the check's heading). `TestEveryCheckHasItsOwnSummary` fails when
   a check has none, or shares one with another check of its analyzer.

The analyzers are guardrails that agents and people hit and fix. A finding is right when there is
a good reason to tell the author "this is not a great idea", even if the code works, and its
message says why and what to write instead. It is wrong when the flagged code is good, idiomatic
Go (the standard library does it, or an API dictates it): then the fix makes the code worse, so
narrow the check to stop reporting it. Never turn a check off or raise a limit to quiet it.

## Commits

Use [conventional commits](https://www.conventionalcommits.org/) with a lowercase subject:
`feat: add the dupl analyzer`, `fix: skip generated files in emptyid`, `docs: ...`,
`refactor: ...`, `test: ...`, `ci: ...`, `chore: ...`. Release notes are built from the `feat`
and `fix` commits.

## Pull requests

- Keep each PR small and focused on one change; split unrelated fixes into their own PRs.
- Say what changed and how you tested it (the PR template has a checklist).
- A PR needs a green `ci` check and the owner's review before it merges.

For a security problem, don't open an issue or PR: see [SECURITY.md](SECURITY.md).

## Releasing

Releases are built by GoReleaser (`.goreleaser.yaml`) from a version tag. To cut one, tag a
commit on `main` and push the tag:

```sh
git switch main && git pull
git tag v0.1.0
git push origin v0.1.0
```

The `release` workflow then builds `gosloplint` for darwin and linux (amd64 and arm64) and
publishes tar.gz archives, `checksums.txt` and a changelog of the `feat` and `fix` commits as a
GitHub release. `go install ...@latest` and the golangci-lint plugin resolve the tag from the
module proxy, so they need nothing else.

Before tagging:

- The `.custom-gcl.yml` snippets in the README and `docs/golangci-lint.md` pin the plugin to a
  gosloplint tag (`version: v0.1.0`). Bump both to the tag you are about to push, in the same
  PR as anything else the release needs.
- `make release-check` validates `.goreleaser.yaml`, and `make release-snapshot` builds the
  archives into `dist/` without publishing (delete `dist/` afterwards). Both run GoReleaser
  through `go run` at the version `GORELEASER_VERSION` in the Makefile pins, one whose `go.mod`
  needs no newer Go than `mise.toml`'s, with `GOTOOLCHAIN=local` so a mismatch fails instead of
  downloading a toolchain. When you bump Go, bump it too (`@latest` once needed go 1.27.4).
