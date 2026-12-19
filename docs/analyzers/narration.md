# narration

Reports comments that narrate how the code came to be, or hedge, instead of
saying what it is. "This now uses a map" tells a reader about a version of the code they
cannot see; the history belongs in the commit message, and the comment should
say what the code does and why.

Checks:

- `history`: a comment that tells how the code changed. Its block's prose,
  joined across its lines and read case aside, holds a phrase of narration. Each phrase is anchored so that the
  words alone do not report: a subject that is the code, or a change verb.

  | phrase | reported | not reported |
  |---|---|---|
  | `this`/`this <code noun>` + `now`, `no longer`, `used to` | this now returns, this function no longer locks | the cache now holds n entries; the lock is no longer held |
  | `this`/`this <noun>`/`the <noun>` + `was`/`has been`/`got` + changed, switched, updated, converted, renamed, moved, replaced, migrated + to/from/into/with/by/here | this function was changed to take ctx | the value was changed to new |
  | `this`/`these`/`this <noun>`/`the <noun>(s)` + `was`/`were`/`has been` + refactored, rewritten, reworked | the code was refactored; these helpers were rewritten | the column was rewritten; the file was rewritten or replaced (what the program does to its data) |
  | `we`/`it used to` + a verb (be, return, call, take, use, ...) | it used to return a slice | the columns used to compute the hash |
  | `now` + uses, delegates, lives, relies on, goes through | Get now uses the cache; the gate now lives in loadReachable | the data below the truncation point now lives in a block; the key the memory now lives under (where data is at run time: the clause after `now lives` names no file, identifier or unit of code) |
  | `we` + replaced, refactored, rewrote, reworked, renamed, switched from/to/over, used to, changed this/it/the noun to | we replaced the mutex | we change the key to lower case |
  | `previously` opening a sentence, then a comma or a subject | Previously, it panicked | the previously stored value |
  | after, before, since, during, in, with + the/this/that/my/our + refactor, rewrite, rework, ending the clause | simpler after the refactor | after the rewrite rules run; if it fails after a refactor (no particular change); the memberships go later, with the cleanup (a cleanup the program runs) |
  | `per review` opening a clause, `as per review`, `per the review`, a change verb + `per review`, addressing review, requested/suggested in review, review feedback | Per review, the value is cached; renamed per review | the documents waiting for review; a second prompt per review (a rate) |
  | fix(es/ed) the/a bug/issue/regression where/that/when/with | this fixes the bug where | the test for the bug where |
  | `renamed from` opening a sentence or a parenthesis, or after a capitalised name + was/has been; `moved here from` opening a sentence or after this, it, was or a code noun; formerly called/named/known as | Join was renamed from Concat; (renamed from Dump); Pad was moved here from util | rows moved from the source table; a folder renamed from cur to dst; the id it was renamed from; the conversation moved here from another account |
  | a change verb + in/by/for + `#123`/`PR 123`, or `#123` + a change verb | added in #123, (#456) changed | see #123 for why; added in Go 1.21; in a test file, "the bug introduced in PR #1776" (a regression test citing what broke it) |
  | the old/previous/original + implementation, approach, code path | the old implementation | the previous value; "Old approach" in a `Benchmark` function, naming the baseline it measures |
  | added/introduced to fix, address, work around | added to fix a flaky test | |

  The code nouns are function, func, method, type, struct, package, code,
  test, helper, check, logic, implementation, analyzer, handler and wrapper.
  One finding per block, at the line its earliest phrase starts on. A
  paragraph from a line opening with `Deprecated:` to the next blank line is
  godoc's deprecation notice, which says what changed by design ("Deprecated:
  this no longer has any effect"), so it is not read; the rest of the block is.
  Nor is a sentence naming a release (`v1.2`, `version 1.2`, `Go 1.21`):
  "Renamed from Pad in v0.144.0" tells a caller what to update, which is
  documentation, not narration. Nor is what a port is kept equal to ("to
  match the original implementation"): it is why the code is written so.

- `warnsign`: two warnings marked in one declaration, or three markers of
  any kind, each within 50 lines of the one before it. A marker is ⚠
  anywhere on a line, or `WARNING:`, `IMPORTANT:`, `CRITICAL:`, `CAUTION:`,
  `NOTE:`, `NB:` (or `Warning:`, `Important:`, `Critical:`, `Caution:`,
  `Note:`, bold or not) opening one. One marker can say "a reader must not
  miss this"; a marker on every comment marks none. `NOTE:` and `NB:` mark
  an aside, so two of them, or one beside a warning, drown nothing and are
  not reported. A unit over that is reported once, at its second marker, and the finding names every
  marker with its line. It does not pick the one to keep: which comment's
  violation breaks something is the reader's call, and the first strong
  word is often not it. A marker line stating an API's stability (`NOTE:
  This API is EXPERIMENTAL`, unstable, subject to change) is a project
  convention like `Deprecated:` and is not counted. Nor is the same note
  repeated on parallel arms of one switch (the same marker and opening
  words in another `case`): `NOTE: always modify pendingHistograms and
  histogramSeries together` on each histogram case is one invariant stated
  where it holds. A unit is the innermost of: a top-level declaration,
  its doc and body together; one spec of a grouped `type ( ... )`,
  `const ( ... )` or `var ( ... )`, with its doc and line comment (a comment
  between specs belongs to the group); one field of a struct type or one
  method of an interface type, with its doc and line comment, named
  `Type.Field`; one element of a composite literal of 30 lines or fewer,
  a test table's row, with the comments on its lines and the block
  directly above it (a longer element, such as a command literal holding a
  long `Run` func, is code and counts in its declaration). Each
  documents a separate thing a reader looks up on its own, so a marker on
  each is not overuse. Otherwise a function body is one unit with its doc. A
  comment block outside every declaration is its own unit. One block counts
  once however many of its paragraphs open with a marker, as a long doc
  listing values with a note under some does; a second marker in the same
  paragraph counts again. Markers more than 50 lines apart are not read
  together: in one long function each warns of its own hazard where it
  applies, so a unit's markers are split into runs at such gaps and each
  run is read alone. An icon in a row of
  a markdown table (a line holding `|` in a comment with a `---|---` header
  rule, as a type doc's table marking its debug-only rows with ⚠) is a table cell, not a
  warning, and is not counted. A single marker is never reported: `Note:`
  is ordinary Go documentation.

- `restate`: a one-line doc comment that repeats its function's name:
  `// Name verbs ...`. The verb is the name's leading word in the third person
  (`SetRaw sets`, `ClearRaw clears`), or `Reset...` with `sets`, or `Get...`
  with `returns`; and every word after it is one of the name's words or
  filler: the, a, given, relative, key, value, back, zero, specified. The
  comment must be the whole doc, one sentence with no inner punctuation.
  An exported function of no parameters, no results and one plain statement
  is not reported (`// HideCursor hides the cursor.`): its name is all there
  is to say, and Go wants the doc. `// SetRaw sets the relative key.` and `// ResetFailureCount sets the
  failure count back to zero.` are reported; `// Close closes the input.`
  names what is closed, which the name does not, and is not. A comment
  that says where, when or why (`sets the key under the lock`) is not. An
  exported name needs its doc, so its finding asks for what to add; an
  unexported one's may be dropped. A `Test`, `Benchmark`, `Fuzz` or
  `Example` function in a test file has no contract: its finding asks what
  behaviour the test proves and why, or to drop the comment
  (`// TestV3Hash tests hash.`).

- `hedge`: a comment that admits the code is a stand-in: `for simplicity`,
  `simplified version`, `in a real implementation`, `in production you
  would`, `placeholder implementation`, `not yet implemented`. A bare
  "placeholder" is not one (a versionstamp placeholder is a domain term).
  A `for simplicity` is a hedge only when its sentence names a corner the
  code cuts (just, we'll, not implementing, doesn't handle, skip, ignore,
  assume, hard-coded, naive, instead of, for now): "a blockQuerier is used
  for simplicity" and "short circuit for simplicity, and avoiding
  allocations" justify a design choice and are not reported. Two hedges
  name their own fix: one about an unused parameter ("t unused: direct exec
  for simplicity") says to drop the parameter; a `not yet implemented` or
  `placeholder implementation` on a function that returns an error or takes
  an `http.ResponseWriter`, yet never fails (no panic, no non-nil error, no
  `http.Error`, no status of 400 or more), says a stub must fail until it
  is written: a handler answering 200 `{"removed":0}` tells every caller the
  work was done. A `TODO: ... not yet implemented` at the top of a file
  whose functions are written is stale, and the message says to delete it
  or name what is still missing. Not reported: `simplified version of X`
  documenting a function whose body is one call (`DownloadFileSimple`
  filling in `DownloadFile`'s options), a wrapper that cuts no corner, or
  saying what it leaves out ("a simplified version without mouse
  movement"); `not yet implemented` in a sentence naming the requirement or
  ticket to come (`R17`, `ENG-204`); and `not yet implemented` above a call that skips the test (`t.Skip`, a
  `skipIfNoServer` helper), within three lines or further down the same
  test, which says why the test, or a case of its table, skips, a fact about
  the product.

- `temporary`: a comment that says the code will change, with nothing
  tracking what ends it: `for now`, `temporary workaround` (or hack, fix,
  solution, shim, ..., as whole words: a `temporary fixture` is none),
  `temporarily disabled` (or skipped, hard-coded,
  stubbed, ...), `this is temporary`, `until we` migrate (or add,
  implement, support, fix, switch, replace, remove, ...). An issue (`#123`,
  "issue") or a link in the sentence tracks it, and so does a `TODO(owner)`
  anywhere in the block (`// For now. TODO(bep)`). A `for
  now` counts only when it is about the code: opening a clause (`For now,
  ...`) or in a clause with we, just, only, simplified, no-op or TODO.
  "Another replica owns this for now", "no room for now" and "an agent
  that is only missing for now" are the program's state, not the code's,
  and are not reported; nor is `for
  now()`, or a `for now` whose sentence gives its reason or its end
  (because, since, until, unless, once, while, pending, "so", "as it",
  "see"), or whose next sentence says what ends it ("Finer permissions come
  with user accounts"). Beside a `TODO` with no owner, the message asks for
  the owner alone. A `temporarily disabled` (or skipped, ...) counts when what is
  disabled is code: it opens its clause, or follows we, a test, check,
  feature, rule or handler, or a declaration named first ("Batch is
  temporarily disabled"); "the account is temporarily disabled" is a state
  the program checks. A temporary comment that keeps code for a need to
  come ("for future validation") names its own fix: delete the branch no
  case takes, and add it back with the code that needs it.

- `uncertain`: a comment that guesses at what the code does: `this should
  work` (or it, that, which; be fine, be safe, suffice, ...), `probably fine` (or safe, works,
  redundant, ...), `I think`, `I believe`, `not sure if`, `hopefully`,
  `seems to work`. In a test file a `should` is the test's expectation and
  is not read, and a `should` with another subject states a requirement
  ("Cleanup should work even if Provision fails"). "a 401 probably means the
  key was revoked" is about the world, not the code. Neither is reported,
  nor a `probably enough` on a capacity hint ("probably enough up front to
  not need to reallocate"), an estimate nothing can test; nor a sentence that
  already says what is not known or what acting on it may cost ("not sure if
  this is necessary, and it may preclude some rollover patterns").

  One finding per block and check; text inside closed quotes is not read.

```go
// Bad: the comment is a changelog.
// Get now uses the cache; previously, it went to the store (#123) changed.
func (s *Store) Get(id string) (*Row, error)

// Good: what it does, and why.
// Get reads the cache first; a miss goes to the store and fills the cache.
func (s *Store) Get(id string) (*Row, error)
```

Only comments are read, never string literals. Go directive lines
(`//go:build`, `//nolint:x`, `//gosloplint:ignore`) are not prose, and a
comment above the package clause that is not its doc (a license header, a
build constraint's note), or any block naming a copyright or an SPDX license,
is skipped. Generated files are skipped. `history` skips text inside a closed
`"…"`, `` `…` `` or `“…”` pair, so a quoted example such as a reply format
(`"#3: renamed it"`) is not narration; an unclosed quote hides nothing.
Test files are read like any other:
a test's "the bug where" or "regression for #123" says what it guards, and
needs a change verb before it is narration. A file that forks the Go
standard library keeps upstream's comments and is skipped by every check:
one under a `go_templates` directory, or one whose header opens with the
Go Authors' copyright ("Portions Copyright The Go Authors" in a project's
own header is not a fork).

Flags:

- `-narration.disable` (default empty): comma-separated checks not to run,
  `history`, `warnsign`, `restate`, `hedge`, `temporary` and `uncertain`.
  In golangci-lint it is the `narration.disable` setting.

Each finding carries its check as its category (`narration:temporary`).
Before v0.12.0 the `temporary` and `uncertain` findings did not exist and
`for now` was under `narration:hedge`, so a baseline that held one needs
rewriting with `gosloplint baseline`.

## How to fix

### `history`

Say what the code does now and why; the story of the change
belongs in the commit message. A rename callers must follow keeps its
release: `Renamed from Dump in v0.14.0` is not reported.

```go
// Before
// failure is now LOGGED (it used to be swallowed by an `if err == nil`), so
// the underlying DB error is finally visible.

// After
// A failure is logged, so the DB error is visible.
```

### `warnsign`

When no marker is a warning (only `NOTE:` and `NB:`), drop them all: keep as
plain sentences those that say why, and cut those that recount a change.
Otherwise keep one marker, on the comment whose violation breaks something (lost
data, a deadlock, a leak), and make the others plain sentences that say
what goes wrong. The finding lists every marker; it does not choose, as
the first `IMPORTANT:` may be narration while a `NOTE:` holds the
ordering that prevents a deadlock.

```go
// Before
// NOTE: No per-directory CLAUDE.md is created for any agent.
// ...
// NOTE: Claude settings are installed by the agent at startup, not here.
// ...
// NOTE: Witness hooks are installed by witness/manager.go:Start().
// IMPORTANT: the stale-hook check must run before the idempotency check.

// After
// No per-directory CLAUDE.md is created for any agent.
// ...
// Claude settings are installed by the agent at startup, not here.
// ...
// Witness hooks are installed by witness/manager.go:Start().
// IMPORTANT: the stale-hook check must run before the idempotency check.
```

### `restate`

An exported name needs its doc, so say what the name cannot:
what nil or the zero value does, the errors it returns, whether it is safe
for concurrent use, its side effects. An unexported function may lose the
comment instead. A test's doc says what behaviour the test proves and why,
or goes.

```go
// Before
// Keys returns the keys.

// After
// Keys returns the keys in insertion order; a nil map has none. It is
// not safe for concurrent use with Set.
```

### `hedge`

Say as plain fact what the code does, what it leaves out and what a caller
meets there. Do not build the missing part to silence the finding: that is
work of its own, with its own tests and review.

```go
// Before
// This is a simplified version that may need refinement for some types.
fmt.Printf("struct field %s\n", name)

// After
// A struct field is printed, not set: the tool reads no nested values.
fmt.Printf("struct field %s\n", name)
```

A hedge excusing an unused parameter goes with the parameter: drop it from
the signature and its callers, or, when an interface or callback type fixes
the signature, say which. A stub that answers success must fail until it is
written:

```go
// Before
// gc is a no-op stub (GC not yet implemented in the new store).
func (s *Server) gc(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"removed": 0})
}

// After
// gc is not written yet for the new store; it answers 501.
func (s *Server) gc(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "gc is not implemented for the new store", http.StatusNotImplemented)
}
```

### `temporary`

Link the issue that removes it, or write a `TODO(owner)` naming what ends
it. If this is how the code is meant to work, say that plainly and drop the
hedge.

```go
// Before
// For now, server mode is required.

// After
// Server mode is required until embedded mode returns (#5520).
```

A `TODO` beside it that says what ends it needs only an owner: `TODO(ana):
stream the answer`.

Code kept for later is deleted, not tracked:

```go
// Before
if tt.expectError {
	// For now, we don't expect errors, but this is for future validation
	return
}

// After: the branch and the expectError field no row sets are gone.
```

### `uncertain`

Test the claim, then state it plainly; if it cannot be known, say what is
unknown and why.

```go
// Before
// Close should be fine to call twice.

// After
// Close is idempotent: a second call returns nil (TestCloseTwice).
```

A doubt about a choice, not about what the code does, is settled by no test.
Say what was chosen, why, and what would change it:

```go
// Before
// I'm not sure we should even warn, but let's do that for now.

// After
// Warn, not fail: the modules' Git data is read already. An error here would
// break sites that work without the local repository's.
```

## When an ignore is right

"False positive" alone is not a reason: each phrase tells a reader something
the code does not show or cannot keep true. An ignore is right when:

- the comment quotes an external text whose wording is fixed (a spec, an
  RFC, an upstream API's documentation);
- a test pins a past bug's behaviour and must name the old behaviour to say
  what it guards (prefer naming the issue: "regression for #123" is not
  reported);
- a marker is required by a tool that reads it.
