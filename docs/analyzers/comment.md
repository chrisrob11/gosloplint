# comment

Reports comment blocks longer than a limit for their kind, and packages
whose comment density runs past a ceiling. Generated prose that restates the
code costs every later reader, and an agent reading the package pays for it
on every request. The limits are hard on purpose: each finding says what to
cut and what to keep, so a block is shortened, not deleted.

Checks:

- `length`: a comment block over its kind's limit, in lines. The kind is the
  node the block documents, read from the AST:

  | kind | documents | default limit |
  |---|---|---|
  | `package` | the package clause | 60 |
  | `file` | nothing, at the top level: a header above the package clause, a section comment between declarations | 20 |
  | `type` | a type declaration | 10 |
  | `func` | a func or method declaration | 8 |
  | `field` | a struct field or interface method | 4 |
  | `value` | a const or var declaration | 8 |
  | `inline` | nothing, inside a declaration but outside any function body: a comment between the rows of a table | 3 |

- `body`: an `inline` block inside a function body or a function literal,
  over the `inline` limit. A long explanation in a body is a sign the code
  wants a name, so it is its own check with its own fix.

- `density`: a package whose non-test, non-generated files are more than 20%
  comment lines, over their non-blank lines. A line with code and a trailing
  comment is code. A header is in no count, neither comment nor code: a
  comment above the package clause that is not its doc (a license header),
  or any block naming a copyright or an SPDX license, so a short file under
  a long license is not dense. A package under 100 non-blank lines is not
  held to it. It is reported once, on the package clause of the file with the most
  comment lines, preferring a file that declares something over a `doc.go`,
  and the message names that file.

Each finding carries its check as its category (`comment:length`,
`comment:body`, `comment:density`), which a baseline key and an ignore
directive name. Before v0.11.0 `length` and `density` carried none, so a
baseline that held them under `comment` needs rewriting with
`gosloplint baseline`.

Go directive lines (`//go:generate`, `//nolint:x`, the escape itself) are
not prose and are not counted, nor is the blank `//` gofmt puts before a
directive it moves to the end of a doc comment. Nothing exempts a package
from the density ceiling but an ignore, disabling the check, or raising it.
Generated files are skipped. Density is per package pass, over its non-test
files, so a package and its test variant report the same finding.

Flags:

- `-comment.disable` (default empty): comma-separated checks not to run,
  `length`, `body` and `density`.
- `-comment.package`, `-comment.file`, `-comment.type`, `-comment.func`,
  `-comment.field`, `-comment.value`, `-comment.inline` (default 0, meaning
  the limits above): the limit for each kind, in lines. `-comment.inline`
  is also the `body` limit.
- `-comment.density` (default 0, meaning 20): the ceiling, in percent.
- `-comment.density-min-lines` (default 0, meaning 100): the package size,
  in non-blank lines, below which density is not checked.

In golangci-lint they are `comment.disable`, `comment.limits.<kind>`,
`comment.density` and `comment.density-min-lines`.

## How to fix

### `length`

`length` on a doc comment: keep the why and the contract, what a caller
must know (units, defaults, nil, errors, concurrency, a non-obvious
constraint). Cut what restates the name or the signature, step-by-step
narration of the body, history (what it used to do), and examples of the
obvious. If it still does not fit, move the detail to the package doc or a
doc page and link to it. Shorten an exported identifier's doc; never delete
it.

```go
// Before: 11 lines.
// Load loads the row with the given id from the store. It takes an id,
// which is a string, and returns a row and an error. First it checks the
// cache; if the row is there it returns it. Otherwise it queries the
// database, decodes the row and puts it in the cache. It used to go to
// the database every time, which was slow.
// ...
func (s *Store) Load(id string) (*Row, error)

// After: the contract a caller needs.
// Load returns the row with this id, from the cache when it holds one. A
// cached row may have been deleted since; callers that must know re-check
// under the lock. It returns ErrNotFound for an unknown id.
func (s *Store) Load(id string) (*Row, error)
```

`length` on a `file` comment documents nothing: make what matters the doc
comment of the declaration it explains, and cut the rest. On an `inline`
comment between table rows, cut what restates the rows; keep only what the
values cannot say.

### `body`

Move the lines the comment explains into a function whose name
and doc comment carry the explanation, and cut whatever narrates what the
next lines do.

```go
// Before
func (r *Runner) Run(ctx context.Context) error {
	// Drain the queue before we stop: a job taken but not finished would
	// be lost, so we wait for every worker to report, then close the
	// results channel, which tells the collector there is nothing more,
	// and only then return.
	r.wg.Wait()
	close(r.results)
	return nil
}

// After
func (r *Runner) Run(ctx context.Context) error {
	r.drain()
	return nil
}

// drain waits for every worker to finish its job, then closes results, so a
// job taken is never lost.
func (r *Runner) drain() {
	r.wg.Wait()
	close(r.results)
}
```

### `density`

Start with the file the message names. Cut comments that
restate the code, narrate the next lines or recount history; shorten doc
comments on exported identifiers rather than delete them. A package of
interfaces that is mostly documentation is the rare case for the ignore
below.

## When an ignore is right

"False positive" alone is not a reason: a long block costs every reader,
however true it is. An exemption is right when:

- the block is a specification the code follows, such as a grammar, a wire
  format or a state table, and splitting it would hide it
  (`//gosloplint:comment-ok the grammar is the spec this parser follows`);
- the package is an API whose documentation is its product, such as an
  interface package, past the density ceiling with every comment earning
  its place (`//gosloplint:ignore comment <reason>` above `package`).

One block that needs the room is exempted with a directive line inside it,
and the reason is required: an escape with no reason is reported, and
exempts nothing. It covers `length` and `body`.

```go
// Grammar, one production per line:
// ...
//gosloplint:comment-ok the grammar is the spec this parser follows
```

A reason that would fit any comment ("intentional", "ok", "by design")
exempts nothing and is reported, as a missing one is.

The general [`//gosloplint:ignore`](../ignore.md) works too, naming the
check (`comment:length`, `comment:body`, `comment:density`). It is reported
when stale.
