# comment

Reports comment blocks longer than a limit for their kind, runs of comments
narrating each step of a function, and packages whose function bodies are
comment-dense. Generated prose that restates the code costs every later
reader, and an agent reading the package pays for it on every request. The
limits are hard on purpose: each finding says what to cut and what to keep,
so a block is shortened, not deleted. The checks split by fix.

Checks:

- `length`: a doc comment over its kind's limit, or a comment attached to no
  declaration over the `file` limit. The kind is the node the block
  documents, read from the AST:

  | kind | documents | default limit |
  |---|---|---|
  | `package` | the package clause | 60 |
  | `file` | nothing: a header above the package clause, a section comment between declarations, or between the fields or methods of a type | 20 |
  | `type` | a type declaration | 10 |
  | `func` | a func or method declaration, or an interface method | 8 |
  | `field` | a struct field, or an interface embedded in an interface | 4 |
  | `value` | a const or var declaration | 8 |
  | `inline` | nothing, inside a declaration but outside any function body: a comment between the rows of a table | 3 |

  An interface method's doc is its contract, so it is held to the `func`
  limit. A comment between an interface's methods, set apart by a blank
  line, heads the group below it: it is a `file` comment, named a section
  comment in the message.

- `field`: a struct field's doc over the `field` limit.

- `inline`: an `inline` block over its limit, outside any function body.

- `body`: an `inline` block inside a function body or a function literal,
  over the `inline` limit, above code a function could take: two statements
  or more before the next blank line or comment, or one that holds more than
  one of its own. A long why on a `case` or `select` clause, above a single
  statement (a `return`, an assignment, a guard such as `if !ok { return }`)
  or closing a block is not reported: there is nothing to extract.

- `narrates`: three or more comments in a row in one block of a function
  body, each one line directly above the statement it names, that open with
  a step (`Step 1`, `First`, `Then`, `Finally`) or an imperative verb
  (`Create`, `Check`, `Return`, ...) and give no reason (no because, since,
  so, otherwise, avoid, must, never, unless, instead, before, after). A
  one-word label (`// Setup`) is not narration.

- `density`: a package whose comments inside function bodies are more than
  20% of those comments and its code lines, in its non-test, non-generated
  files. Doc comments, field docs and section comments are in no count: an
  API or schema package is rightly doc-heavy, and narration lives in bodies.
  A line with code and a trailing comment is code. A header (a license, a
  copyright or SPDX notice) is in no count either. A package under 100 such
  lines is not held to it. It is reported once, on the package clause of the
  file with the most comment lines in bodies, preferring a file that
  declares something over a `doc.go`, and the message names that file.

Each finding carries its check as its category (`comment:length`,
`comment:field`, `comment:inline`, `comment:body`, `comment:narrates`,
`comment:density`), which a baseline key and an ignore directive name.
Before v0.12.0 field and inline findings were under `comment:length`, so a
baseline that held them needs rewriting with `gosloplint baseline`.

A file that forks the Go standard library keeps upstream's comments, which
are not its author's to cut, and is skipped by every check: one under a
`go_templates` directory, or one whose header names The Go Authors.

Go directive lines (`//go:generate`, `//nolint:x`, the escape itself) are
not prose and are not counted, nor is the blank `//` gofmt puts before a
directive it moves to the end of a doc comment. Nothing exempts a package
from the density ceiling but an ignore, disabling the check, or raising it.
Generated files are skipped. Density is per package pass, over its non-test
files, so a package and its test variant report the same finding.

Flags:

- `-comment.disable` (default empty): comma-separated checks not to run,
  `length`, `field`, `inline`, `body`, `narrates` and `density`.
- `-comment.package`, `-comment.file`, `-comment.type`, `-comment.func`,
  `-comment.field`, `-comment.value`, `-comment.inline` (default 0, meaning
  the limits above): the limit for each kind, in lines. `-comment.field` is
  the `field` limit, and `-comment.inline` the `inline` and `body` limit.
- `-comment.density` (default 0, meaning 20): the ceiling, in percent.
- `-comment.density-min-lines` (default 0, meaning 100): the package size,
  in comment lines in bodies and code lines, below which density is not
  checked.

In golangci-lint they are `comment.disable`, `comment.limits.<kind>`,
`comment.density` and `comment.density-min-lines`.

## How to fix

### `length`

On a doc comment, trim it to the contract: what it returns, its errors,
what nil or the zero value does, whether it is safe for concurrent use, a
non-obvious constraint. Cut what restates the name or the signature,
step-by-step narration of the body, history (what it used to do), and
examples of the obvious. If it still does not fit, move the detail to the
package doc or a doc page and link to it. Shorten an exported identifier's
doc; never delete it.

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

A `file` comment is attached to no declaration: make what matters the doc
comment of the declaration it explains, or the package doc, and cut the
rest. A section comment between a type's members keeps what the group
shares (a contract, an invariant) and moves the rest to the type's doc or
to the members it is about.

```go
// Before: 25 lines between the package clause and the imports, explaining
// how a suspended subscription is told from a bad key.

// After: the doc of the function that tells them apart.
// failSuspended rests a key whose 401 follows an answered request: Azure
// disables a spending-limited subscription when its credit runs out.
func failSuspended(k Key) { /* ... */ }
```

### `field`

A field's doc says what the field holds, its unit and what its zero value
means. Move user-facing configuration docs (syntax, examples, every
accepted value) to the type's doc or a doc page and link it.

```go
// Before
type Options struct {
	// Retry is the retry policy. Write it as "3x200ms" for three tries
	// 200ms apart, "exp:5" for five tries backing off, or "off". In the
	// config file it is the retry: key; on the command line, --retry.
	// The default is "3x200ms".
	// Example: retry: exp:5
	Retry string
}

// After: the field's meaning here, the syntax on the doc page.
type Options struct {
	// Retry is the retry policy, "3x200ms" when empty; see docs/retry.md.
	Retry string
}
```

### `inline`

Cut what restates the lines beside it and keep only what the code cannot
say, or move the explanation to the doc comment of the declaration it sits
in.

```go
// Before
var limits = map[string]int{
	// The free plan gets ten requests per minute because the free plan
	// is meant for trying the product out, and ten is enough to try it,
	// while the paid plan gets a thousand.
	"free": 10,
	"paid": 1000,
}

// After
// limits are requests per minute by plan: the free plan is for trying
// the product, and ten is enough for that.
var limits = map[string]int{"free": 10, "paid": 1000}
```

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

### `narrates`

Delete the narration: the code already says what each step does. Keep a
comment only where it says why (a constraint, an invariant, an order that
matters), and give a step that needs a name a function of its own.

```go
// Before
// Create the buffer
buf := make([]byte, 0, n)
// Read the header
hdr, err := readHeader(r)
// Check the error
if err != nil {
	return err
}

// After
buf := make([]byte, 0, n)
// The header precedes the body on the wire, so it is read first.
hdr, err := readHeader(r)
if err != nil {
	return err
}
```

### `density`

Start with the file the message names. Cut comments in function bodies
that narrate the next lines, restate the code or recount history, and keep
the ones that say why. Doc comments are not counted, so shortening them
does not help.

## When an ignore is right

"False positive" alone is not a reason: a long block costs every reader,
however true it is. An exemption is right when:

- the block is a specification the code follows, such as a grammar, a wire
  format or a state table, and splitting it would hide it
  (`//gosloplint:comment-ok the grammar is the spec this parser follows`);
- the bodies of a package implement a specification line by line (a
  protocol state machine, a parser for a published grammar) and each
  comment cites the rule it follows
  (`//gosloplint:ignore comment:density <reason>` above `package`).

One block that needs the room is exempted with a directive line inside it,
and the reason is required: an escape with no reason is reported, and
exempts nothing. It covers `length`, `field`, `inline` and `body`.

```go
// Grammar, one production per line:
// ...
//gosloplint:comment-ok the grammar is the spec this parser follows
```

A reason that would fit any comment ("intentional", "ok", "by design")
exempts nothing and is reported, as a missing one is.

The general [`//gosloplint:ignore`](../ignore.md) works too, naming the
check (`comment:length`, `comment:narrates`, ...). It is reported when
stale.
