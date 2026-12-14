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
a finding says it "contains the banned word", with no suggestion. A word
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
