# narration

Reports comments that narrate how the code came to be instead of saying what
it is. "This now uses a map" tells a reader about a version of the code they
cannot see; the history belongs in the commit message, and the comment should
say what the code does and why.

Checks:

- `history`: a comment block whose prose, joined across its lines and read
  case aside, holds a phrase of narration. Each phrase is anchored so that the
  words alone do not report: a subject that is the code, or a change verb.

  | phrase | reported | not reported |
  |---|---|---|
  | `this`/`this <code noun>` + `now`, `no longer`, `used to` | this now returns, this function no longer locks | the cache now holds n entries; the lock is no longer held |
  | `this`/`this <noun>`/`the <noun>` + `was`/`has been`/`got` + changed, switched, updated, converted, renamed, moved, replaced, migrated + to/from/into/with/by/here | this function was changed to take ctx | the value was changed to new |
  | `this`/`these`/`this <noun>`/`the <noun>(s)` + `was`/`were`/`has been` + refactored, rewritten, reworked | the code was refactored; these helpers were rewritten | the column was rewritten; the file was rewritten or replaced (what the program does to its data) |
  | `we`/`it used to` + a verb (be, return, call, take, use, ...) | it used to return a slice | the columns used to compute the hash |
  | `now` + uses, delegates, lives, relies on, goes through | Get now uses the cache | |
  | `we` + replaced, refactored, rewrote, reworked, renamed, switched from/to/over, used to, changed this/it/the noun to | we replaced the mutex | we change the key to lower case |
  | `previously` opening a sentence, then a comma or a subject | Previously, it panicked | the previously stored value |
  | after, before, since, during, in, with + the/this/that/my/our + refactor, rewrite, rework, ending the clause | simpler after the refactor | after the rewrite rules run; if it fails after a refactor (no particular change); the memberships go later, with the cleanup (a cleanup the program runs) |
  | per/addressing review, requested/suggested in review, review feedback | per review | the documents waiting for review |
  | fix(es/ed) the/a bug/issue/regression where/that/when/with | this fixes the bug where | the test for the bug where |
  | `renamed from` opening a sentence or a parenthesis, or after a capitalised name + was/has been; moved here from; formerly called/named/known as | Join was renamed from Concat; (renamed from Dump) | rows moved from the source table; a folder renamed from cur to dst; the id it was renamed from |
  | a change verb + in/by/for + `#123`/`PR 123`, or `#123` + a change verb | added in #123, (#456) changed | see #123 for why; added in Go 1.21 |
  | the old/previous/original + implementation, approach, code path | the old implementation | the previous value |
  | added/introduced to fix, address, work around | added to fix a flaky test | |

  The code nouns are function, func, method, type, struct, package, code,
  test, helper, check, logic, implementation, analyzer, handler and wrapper.
  One finding per block, at the line its earliest phrase starts on. A
  paragraph from a line opening with `Deprecated:` to the next blank line is
  godoc's deprecation notice, which says what changed by design ("Deprecated:
  this no longer has any effect"), so it is not read; the rest of the block is.
  Nor is a sentence naming a release (`v1.2`, `version 1.2`, `Go 1.21`):
  "Renamed from Pad in v0.144.0" tells a caller what to update, which is
  documentation, not narration.

- `warnsign`: a second warning marker in one declaration. A marker is ⚠
  anywhere on a line, or `WARNING:`, `IMPORTANT:`, `NOTE:`, `CAUTION:`,
  `NB:` (or `Warning:`, `Important:`, `Note:`, `Caution:`, bold or not)
  opening one. One marker can say "a reader must not miss this"; a marker on
  every comment marks none. So each unit may hold one, and every marker after
  the first is reported. A unit is the innermost of: a top-level declaration,
  its doc and body together; one spec of a grouped `type ( ... )`,
  `const ( ... )` or `var ( ... )`, with its doc and line comment (a comment
  between specs belongs to the group); one field of a struct type or one
  method of an interface type, with its doc and line comment, named
  `Type.Field`; one element of a composite literal, a test table's row,
  with the comments on its lines and the block directly above it. Each
  documents a separate thing a reader looks up on its own, so a marker on
  each is not overuse. Otherwise a function body is one unit with its doc. A
  comment block outside every declaration is its own unit. One block counts
  once however many of its paragraphs open with a marker, as a long doc
  listing values with a note under some does; a second marker in the same
  paragraph counts again. A single marker is never reported: `Note:` is
  ordinary Go documentation.

- `restate`: a one-line doc comment, `// Name verbs ...`, that repeats the
  function's name. The verb is the name's leading word in the third person
  (`SetRaw sets`, `ClearRaw clears`), or `Reset...` with `sets`, or `Get...`
  with `returns`; and every word after it is one of the name's words or
  filler: the, a, given, relative, key, value, back, zero, specified. The
  comment must be the whole doc, one sentence with no inner punctuation.
  `// SetRaw sets the relative key.` and `// ResetFailureCount sets the
  failure count back to zero.` are reported; `// Close closes the input.`
  names what is closed, which the name does not, and is not. A comment
  that says where, when or why (`sets the key under the lock`) is not.

- `hedge`: a comment that admits the code is not the real thing: `for now`,
  `for simplicity`, `simplified version`, `in a real implementation`, `in
  production you would`, `placeholder implementation`, `not yet implemented`.
  A bare "placeholder" is not one (a versionstamp placeholder is a domain
  term), and neither is `for now()`. A `for now` whose sentence gives its
  reason or its end is not one either: because, since, until, unless, once,
  while, pending, "so", "as it", an issue (`#123`, "issue"), a link, or
  "see". One finding per block, text inside closed quotes is not read.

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
needs a change verb before it is narration.

Flags:

- `-narration.disable` (default empty): comma-separated checks not to run,
  `history`, `warnsign`, `restate` and `hedge`. In golangci-lint it is the `narration.disable`
  setting.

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

Keep the marker on the one comment a reader must not miss, and
make the others plain sentences that say what goes wrong.

```go
// Before
// NOTE: No per-directory CLAUDE.md is created for any agent.
// ...
// NOTE: Claude settings are installed by the agent at startup, not here.
// ...
// NOTE: Witness hooks are installed by witness/manager.go:Start().

// After
// No per-directory CLAUDE.md is created for any agent.
// ...
// Claude settings are installed by the agent at startup, not here.
// ...
// IMPORTANT: Witness hooks are installed by witness/manager.go:Start(); a
// second install here would run each hook twice.
```

### `restate`

Say what the name cannot (where, when, why, what it guards), or
delete the comment from an unexported function.

```go
// Before
// SetRaw sets the relative key.

// After
// SetRaw stores key as given, without joining it to the prefix.
```

### `hedge`

For `for now`, name what ends it, or delete it. For the others,
write the code the comment promises, or say what it does and why it stops
there.

```go
// Before
// Only "off" is supported for now.

// After
// Only "off" is supported until the server reports modes (#5520).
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
