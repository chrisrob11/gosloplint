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
  comment in the message. A `Test`, `Benchmark`, `Fuzz` or `Example`
  function's doc has no contract to state, nor does a function's that takes
  a `*testing.T` or a `testing.TB` in any file: its finding asks what
  behaviour the test proves and why, and to cut the history.

  Lines that are not prose are not counted: a blank `//`, the line that
  opens an item of a list of two or more, a line of a code block (indented,
  as godoc reads one), a line with no word in it, such as a drawing's, and
  generator input (`// @Summary` as swaggo reads, `// +optional` and
  `// +kubebuilder:...`). The line of a drawing may have words in it: a
  timeline (`Chunk 1: [-------]`), a box, a scale of numbers. The first four
  are free only up to the limit again, so no block is ever over twice its
  limit, but for one that is a syntax or a drawing with next to no prose, at
  most half the limit: up to 20 lines of it are free (the directive syntax
  an `UnmarshalCaddyfile` documents). An example in Go is not one, as an
  example can be cut, and neither is a list with sentences set as code is.
  The message gives both counts: `14 lines (11 counted: ...)`.

- `field`: a struct field's doc over the `field` limit. The fix follows
  what the doc is: one shared by several fields, the encoding of a bitmask,
  an API schema's description, a value a user configures, or a rule. For a
  field with a struct tag it also says what to do where a generator prints
  the comment as the field's reference: keep it on the field, and exempt it.

- `inline`: an `inline` block over its limit, outside any function body.

- `body`: an `inline` block inside a function body or a function literal,
  over the `inline` limit, above a block of code that makes a function: six
  statements or more before the next blank line or comment, nested ones
  counted, that can move as they stand. The message names the lines, what
  the function takes and gives back, and the type it is a method of. The
  lines end where the comment's subject does: a comment above two `if`s that
  uses only names of the first explains the first. Lines can not move, and the block is `body-why`, when they share more than four
  values in or two out with the code around them, or hold a `defer` (it
  would run at the new function's end), a `break`, `continue` or `goto` out
  of them, a `return` from the middle of the function other than an error's,
  or a type or constant only this function sees. Lines that change the fields
  of a receiver passed by value go into a method of its pointer, as a value's
  method would change a copy and lose them. A long why on a `case` or
  `select` clause, above a single statement that holds at most one of its
  own (a `return`, an assignment, a guard such as `if !ok { return }`) or
  closing a block is not reported. Disabling `body` disables the three
  checks below too.

- `body-doc`: a long block opening a declared function's body that
  explains the whole function: it sits above every statement of the body, or
  the function has no doc comment and the block reads as one, opening with the
  function's name or saying "this function". It belongs in the
  function's doc comment. One opening `main` is the command's
  documentation, which belongs in the package doc. Not `body-doc`: a block
  that is the why of the first lines rather than of the function, where
  the first statement branches on a name the comment uses (caddy's "dynamic
  upstreams are tracked in a separate map" above `if dynamic`), or the
  comment says in what order two statements run (first, before, after,
  order) and uses two names or more of the first two (magpie's "the move's
  state goes first" above `moving := moveState()`); nor one that names a
  local variable of the function, opens with a step the lines take, or says
  "this" of what the first statement names ("without this clone" above
  `x.Clone()`). Moved into the doc it would lose the lines it is about; it
  falls to `body-why` or `body`, by what sits below it.

- `body-why`: a long block with nothing below it to extract: inside a
  composite literal (a test table, a struct value) or another expression;
  opening a `t.Run` subtest, or above subtests, whose names already say what
  they check; documenting a closure, which is already a function; above one
  statement, a call with the `if` that checks it or its `defer`, an
  assignment and the `return` of what it set, or a guard (an `if` with no
  `else` whose body ends in a `return` or a branch); above lines too few,
  or too tied to the code around them, to be a function; or above a setup
  when it names what the lines past the blank line do: more of it than of
  what the setup does, or what it opens with, where they read two values of
  the setup. It is trimmed to
  its why, and where the lines open with a call of a function of the module
  that the comment speaks of (by its name, or half of the words in it), the
  message names that function's doc for what is true of every call. A
  block of seven lines or more is about more than the lines below it: the
  message names the number constant they use, if the comment speaks of it,
  whose doc is the place for why it has its value, or the function, whose doc
  is the place for a method it follows from start to end. So is a comment
  over the `length` limit on a local `var`: it is about the lines that use
  the variable, not about a value.

- `body-history`: a long block in a body that recounts history: "the
  previous code", "the old implementation", "it used to", "this fixes the
  bug", "before this fix". The story goes to the commit message. "The old
  version" is not history: it is as often a value the code reads (the
  version a package manager records) as the code's past. Nor is a state the
  code still meets: rows written before this fix, a default that preserves
  the old behavior.

- `narrates`: three or more comments in a row in one block of a function
  body, each one line directly above the statement it names, that open with
  a step (`Step 1`, `First`, `Then`, `Finally`) or an imperative verb
  (`Create`, `Check`, `Return`, ...) and give no reason (no because, since,
  so, otherwise, avoid, must, never, unless, instead, before, after). A
  one-word label (`// Setup`) is not narration. A step that tells more than
  its line (a contrast, a default, the values accepted, an issue) does not
  count and is never quoted as the example.

- `narrates-test`: three or more numbered comments (`1.`, `2b.`, `Step 1`)
  in one block of a test, each directly above a statement, however long and
  whatever reason they give. Each numbered step of a test scenario states a
  rule the test checks ("2. Task-level paths override the workspace
  default"), so deleting them loses the spec. Steps that each assert and
  read nothing an earlier one made become a table of `t.Run` subtests; the
  others are one sequence and lose only their numbers, and the message says
  what ties them. A variable a later step sets again before reading it
  (`rec = checkout(...)`), or one set up before the first step that the steps
  only read, ties nothing; one that an earlier step gave to a call made for
  what it does (`Apply(ctx, snapshot, patch)`, which returns an error alone)
  ties the steps that use it. Disabling `narrates` disables it too.

- `density`: a package whose comments inside function bodies are more than
  20% of those comments and its code lines, in its non-test, non-generated
  files. Doc comments, field docs and section comments are in no count: an
  API or schema package is rightly doc-heavy, and narration lives in bodies.
  A line with code and a trailing comment is code, and its comment is not
  named as narration to cut: it is the why of its own line (a field copied
  "(#1003)"). A header (a license, a
  copyright or SPDX notice) is in no count either. A package under 100 such
  lines is not held to it. It is reported once, on the package clause of the
  file with the most comment lines in bodies, preferring a file that
  declares something over a `doc.go`, and the message names that file, the
  lines of its comments that narrate the next line, to cut, and the lines
  of its blocks over the `inline` limit, to trim to their why or, above a
  block of code that makes a function, to move with it.

- `dead-code`: a comment over its limit, in a body or attached to no
  declaration, that is mostly commented-out Go: a run of three lines or
  more, half the comment or more, that parses as statements, declarations
  or a composite literal's elements and holds a call, an assignment, a
  function or a literal. Up to three lines of prose may sit against it. It
  is code to delete, which git keeps, or to restore, not prose to trim, so
  it takes the place of the `length`, `inline` or `body` finding the
  comment would get. Comments with only blank lines between them that parse
  together are one block, and so are those of one statement list; the
  message names the lines of each. In a test, a case left out under a TODO,
  or as a known bug, is the record of a failure: it is restored as a test
  that skips. A declaration's doc is dead code only when it is nothing but
  whole functions (a usage example is documentation); code that a blank line
  sets off from the prose introducing it, such as the script that wrote a
  fixture, is not.

Each finding carries its check as its category (`comment:length`,
`comment:field`, `comment:inline`, `comment:body`, `comment:body-doc`,
`comment:body-why`, `comment:body-history`, `comment:narrates`,
`comment:narrates-test`, `comment:density`, `comment:dead-code`), which a baseline key and an
ignore directive name. Before v0.12.0 field and inline findings were under
`comment:length`, and before v0.13.0 the `body-*` and `narrates-test`
findings were under `comment:body` and `comment:narrates`, so a baseline
that held them needs rewriting with `gosloplint baseline`.

A file that forks the Go standard library keeps upstream's comments, which
are not its author's to cut, and is skipped by every check: one under a
`go_templates` directory, or one whose header opens with the Go Authors'
copyright. A file of the project's own that credits borrowed code
("Portions Copyright The Go Authors") is not a fork.

Go directive lines (`//go:generate`, `//nolint:x`, the escape itself) are
not prose and are not counted, nor is the blank `//` gofmt puts before a
directive it moves to the end of a doc comment. Nothing exempts a package
from the density ceiling but an ignore, disabling the check, or raising it.
Generated files are skipped. Density is per package pass, over its non-test
files, so a package and its test variant report the same finding.

Flags:

- `-comment.disable` (default empty): comma-separated checks not to run,
  `length`, `field`, `inline`, `body`, `narrates`, `density`, `body-doc`,
  `body-why`, `body-history`, `narrates-test` and `dead-code`.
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

On a function's doc, trim it to the contract: what it returns, its errors,
what nil does, whether a method is safe for concurrent use, a non-obvious
constraint. The message names those the signature has. Cut what restates the
name or the signature and history (what it used to do); move why the body
does a thing to the lines that do it. Numbered steps whose order is the
contract stay, with the reason for the order, and so does one example of a
call that callers copy. If it still does not fit, move the detail to the
package doc or a doc page and link to it. Shorten an exported identifier's
doc; never delete it.

When every line left is contract, set the rules out as a list, a line to a
rule: the lines that open an item are not counted, so a list of eight rules
fits beside eight lines of prose. What one error means goes to that error's
doc, and the list names them. The docs of a long parameter list go to the
fields of a struct, where every caller can be changed. A variable that holds
a function has a function's contract.

```go
// Before: 12 lines of prose, every sentence a rule.

// After
// ListAllowed splits namespaces into those the caller may list and the rest.
//
//   - nil namespaces asks for the whole cluster; an empty slice for nothing.
//   - budget is shared by every call of one request.
//   - cached and check must be safe for concurrent use.
//   - a namespace neither answers for is in unchecked.
func ListAllowed(namespaces []string, budget *atomic.Int32, cached, check func(string) (bool, bool)) (allowed, denied, unchecked []string)
```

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

A test's doc says what behaviour the test proves and why it matters; the
story of the bug goes to the commit message, and the steps are in the body.

```go
// Before: 9 lines, half of them what the code used to do.

// After
// TestCompactionKeepsReferences checks that compaction keeps the WAL
// declarations a replay needs until the last exemplar's timestamp, which
// sample timestamps do not bound.
```

A type's doc says what a value of it is, the invariant its fields keep and
what its zero value does; what is about one field goes to that field's doc.
An interface's says what every implementation must guarantee. A variable's
or a constant's says what it holds, its unit and why it has this value; what
is about one entry goes on that entry.

```go
// Before: 12 lines, most of them about one row or another.
// flagAliases maps each old flag to its new name. --out became --output
// in the 2.0 release; --tos is a typo users kept making; ...
var flagAliases = map[string]string{"out": "output", "tos": "to"}

// After
// flagAliases maps a flag no longer documented to the one that replaced it.
var flagAliases = map[string]string{
	"out": "output",
	"tos": "to", // a common typo
}
```

When a type or function is put between a doc and its declaration, the doc
lands on the wrong one, above or below that one's own. The message names the
line each starts at: move the one that opens with another declaration's name
to that declaration. When the whole doc is another's (it opens with the name
of a function that has no doc), move all of it, and write this one its own.

A `file` comment is attached to no declaration: make what matters the doc
comment of the declaration it explains, or the package doc, move reference
detail (a file format, how another program behaves) to a doc page it links,
and cut the rest. A section comment between a type's members keeps what the group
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

Other fields need another cut, and the message says which:

- one doc for several fields: give each field its own line or two, on the
  field;
- a bitmask or a packed value: keep what each bit encodes, which only the
  field can say, and move how it is computed to the code that does it;
- a field of a Kubernetes API type: its doc is the description the CRD and
  `kubectl explain` show, so it stays on the field with its markers; say what
  to set and the default, and move how the controller acts on it to the
  controller;
- one a generator prints as the field's reference, as Caddy's site does with
  its modules' JSON fields: moved to the type or a page, it is lost there.
  Keep on the field all that its user needs, and where that is over the
  limit, exempt it and name the generator;
- any other: keep the rule a writer of the field must keep and the case a
  reader gets wrong (when it is false, and why), and move how the code uses it
  to that code.

```go
// Before
type server struct {
	// host and port are where the server listens. host is empty for all
	// interfaces, which is what a container wants, and port is 0 to let the
	// system pick one, which is what a test wants; the address picked is
	// in addr once Start returns, and addr is empty until then.
	host string
	port int
	addr string
}

// After
type server struct {
	host string // "" for all interfaces
	port int    // 0 for one the system picks
	addr string // the address picked, "" before Start returns
}
```

### `inline`

Cut what restates the lines beside it and keep what a reader changing them
must know. Put what is about one line on that line, as in a table whose rows
differ. Move sources and detail to the doc comment of the declaration the
comment sits in, or to a doc page that comment links.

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

Move the lines the message names into a function whose name and doc comment
carry the explanation, and cut whatever narrates what the lines do. Where the
lines read well in place, trim the comment to its why instead. The
message lists the variables the lines share with the rest: those the new
function takes, and those it gives back. `&x` in the list is a variable
whose address the lines take: pass a pointer to it. When the lines return an
error, the caller must return too (`if err := s.f(); err != nil { return err
}`); when they end the function, return the new one's call (`return s.f()`).
A method of `*T` named where this one is on `T` is on purpose: call it on the
receiver, and the copy this method returns holds the change.

```go
// Before: "move lines 7-15 into a method of *Store taking keep, freed and
// returning freed, an error, and return here when that error is not nil".
func (s *Store) Sweep(keep map[string]bool) (int, error) {
	freed := 0
	// The slow deletion happens after all retires, outside the lock, so
	// hits never wait on it. A crash before it finishes leaves debris for
	// the sweeper, as does a removal failure here: those bytes are not
	// counted freed.
	for name := range s.rows {
		if keep[name] {
			continue
		}
		if err := s.drop(name); err != nil {
			return 0, err
		}
		freed++
	}

	s.log(freed)
	return freed, nil
}

// After
func (s *Store) Sweep(keep map[string]bool) (int, error) {
	freed, err := s.dropRetired(keep)
	if err != nil {
		return 0, err
	}

	s.log(freed)
	return freed, nil
}

// dropRetired deletes the rows not in keep and returns how many. It runs
// outside the lock, so hits never wait on it; what a crash or a failure
// leaves behind is the sweeper's, and is not counted.
func (s *Store) dropRetired(keep map[string]bool) (int, error) { /* ... */ }
```

### `body-doc`

A comment opening a function and explaining all of it is the function's
doc: move it there, trimmed to what a caller needs and why. A comment
opening `main` is the command's documentation: move it to the package doc.

```go
// Before
func cachePermissions(j *job) error {
	// Cache the scripts and the inferred permissions once, to avoid
	// extracting and inferring again later. The activation steps are
	// injected into the built-in job, so scan their scripts and keep the
	// inference aligned with the emitted steps.
	j.scripts = scan("setup")
	// ...
}

// After
// cachePermissions scans the activation job's scripts and infers their
// permissions once, so later steps reuse both and stay aligned with the
// steps emitted.
func cachePermissions(j *job) error {
	j.scripts = scan("setup")
	// ...
}
```

### `body-why`

There is nothing to extract: trim the comment to the why of the lines it
sits on, the constraint or invariant they keep, and cut what narrates them.
What is true of every call of a function, and not of this one alone, goes to
that function's doc, unless the function is generated. A comment above a setup often explains the lines past the
blank line as well, and stays where it is; one about those lines alone goes
above them. A subtest's name already says what it checks: cut what
the name says, or move it into the name. A comment on a closure is its doc:
keep what it does and the constraint it keeps.

```go
// Before
// set up buffered logging for early startup
// so that we can hold onto logs until after
// the config is loaded (or fails to load)
// so that we can write the logs to the user's
// configured output.
logger, flush := bufferedLog()
defer flush()

// After
// Hold the logs until the config says where they go.
logger, flush := bufferedLog()
defer flush()
```

### `body-history`

Cut the story of the change, which belongs in the commit message, and keep
the reason the code is written as it is.

```go
// Before
// Copied rather than read into a full-size buffer. Read returns whatever
// the body has to hand, and the previous code discarded that count and
// appended the whole buffer, so everything past the first chunk arrived
// as NUL bytes.

// After
// Read may return less than the entry, so copy exactly Size bytes.
```

### `dead-code`

Delete the commented-out code, every line range the message names: git keeps
it, and the commit that drops it says where to find it. If it should run,
restore it. Keep one line saying why a case is left out, if a reader needs
it.

```go
// Before
// We are not interested in float compression we're not changing it.
// {
// 	name: "v=rand-steps",
// 	next: func(v float64, i int) float64 { return v + rFloats[i] - 50 },
// },

// After
// Float compression is unchanged, so its cases are left out.
```

A test case commented out because the code fails it is the one record of
that failure. Restore it as a test that skips, so that it is compiled and
found again:

```go
// Before
// TODO: the current implementation suffers this
// {name: "cut after a torn page", pages: 2},

// After
func TestCutAfterATornPage(t *testing.T) {
	t.Skip("#1234: the WAL loses the record after a torn page")
	// ...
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

### `narrates-test`

When each numbered step stands alone and ends in an assertion of its own,
each states a rule the test checks: make them a table of `t.Run` subtests,
or one `t.Run` each, named for its rule, so a failure names the rule that
broke. State that no declaration shows (a server both steps call, a pending
request) can still tie two steps: keep those two in one subtest. When a
later step reads what an earlier one made or may have changed, one checks
nothing on its own, or one changes the test's environment (`t.Setenv`, `t.Cleanup`, `t.Chdir`, all
undone when a subtest ends), the steps are one sequence: the message says
which, and to drop the numbers and keep it as one, saying why where the
order matters, since subtests would break what the later steps prove.

```go
// Before
// 1. Workspace default applies when nothing overrides it.
rec := checkout(req{})
// 2. Task-level paths override the workspace default.
register(task, paths)
rec = checkout(req{})

// After
t.Run("workspace default applies when nothing overrides it", func(t *testing.T) {
	rec := checkout(req{})
	// ...
})
t.Run("task-level paths override the workspace default", func(t *testing.T) {
	register(task, paths)
	// ...
})
```

### `density`

Start with the file the message names, and the lines it lists. Cut the
comments that narrate the next line, restate the code or recount history.
Trim a long block to its why, as its own `body-why` finding says; one above
a block of code that makes a function (a `body` finding) moves with the code
into that function's doc comment, which is not counted. Keep short comments that say
why: a constraint, an invariant, a security reason.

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
exempts nothing. It covers `length`, `field`, `inline`, `body` and its
cases.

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
