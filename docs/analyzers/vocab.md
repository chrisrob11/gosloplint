# vocab

Reports every identifier, declared or used, that contains a banned word. Use
it to finish a rename (a transitional alias makes stopping halfway free, and
only a count of what is left gets a rename done) or to keep a word you have
retired from coming back.

The words come from the `-vocab.words` flag. With none configured, vocab
reports nothing.

```go
// With -vocab.words=age,legacy client
type UserAge struct{ MaxAge int } // reported: UserAge, MaxAge
type LegacyClientID string        // reported
var image, manager, pageSize string // not reported: "age" is not a word in them
```

Matching is by whole camelCase or snake_case word, case-insensitively, never
by substring, so the word `age` does not match `image`. A word with several
parts, written `legacy client` or `LegacyClient`, matches those words in
sequence. Generated files are skipped; test files are not, since a rename is
not done while its tests still use the old name.

Each word is either banned or retired. A bare `word` (or `word=`) is banned:
a finding says it "contains the banned word" and ends `: write it without that word`. A word
written `old=new` is retired: a finding says it "contains the retired word"
and ends `: use new`. With `-vocab.words=TableID=RelationID,tenant`,
`TableID` is reported as retired, `use RelationID`, and `tenant` as banned. A
word with parts may be retired too (`legacy client=modern client`).

By default only identifiers are read. `-vocab.scope` says what is read, and
replaces that default:

- `idents`: every identifier, declared or used;
- `literals`: the contents of string literals, raw and interpreted. A struct
  tag is a string literal, so it is read here: `` `json:"tenant_id"` `` has
  the word `tenant`. Import paths are not read;
- `comments`: the text of every comment, doc and line comments alike, but
  not directives such as `//go:build` or `//gosloplint:ignore`.

In a literal or comment, each run of letters, digits and underscores is split
into words as an identifier is, so `"tenant_id"` matches `tenant` and
`"identity"` does not match `entity`. Each literal or comment is reported
once, at its start, for the first banned word in it.

```go
// With -vocab.words=tenant,TableID=RelationID -vocab.scope=idents,literals,comments
var tableID TableID                   // reported twice, as retired: use RelationID
q := "SELECT * FROM t WHERE tenant=?" // reported: string literal
// Each tenant has one table.         // reported: comment
```

Every finding, in any scope, is suppressed with
`//gosloplint:ignore vocab <reason>` on its line or the line above. There is
no file-wide form of the directive.

Flags:

- `-vocab.words` (default empty): comma-separated banned words, each
  optionally `old=new`.
  In golangci-lint it is the `vocab.words` setting.
- `-vocab.scope` (default `idents`): comma-separated scopes read: `idents`,
  `literals`, `comments`.
  In golangci-lint it is the `vocab.scope` setting.

## How to fix

Rename what holds the word. A retired word names its replacement in the
message; a banned word has none, so choose a name without it.

### A retired word

Use the replacement the message names, in the identifier, literal or
comment.

```go
// With -vocab.words=TableID=RelationID
// Before
func Lookup(id TableID) (*Table, error)

// After
func Lookup(id RelationID) (*Table, error)
```

### A banned word

Rename without it: say what the thing is rather than which generation it
belongs to.

```go
// With -vocab.words=legacy client
// Before
type LegacyClient struct{ /* ... */ }

// After
type V1Client struct{ /* ... */ }
```

Finish a rename across the whole module in one change where you can; a
transitional alias keeps both names alive and the count up.

## When an ignore is right

"False positive" alone is not a reason. The few that hold:

- An external name you do not control: a field of a wire format, a database
  column, a third-party API's identifier (say which).
- Code that exists to translate the old word to the new, such as a
  migration or a decoder of old data.
