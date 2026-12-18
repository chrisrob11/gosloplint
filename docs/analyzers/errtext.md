# errtext

Reports, in non-test code, a decision taken on an error's message text.
The text changes the day the producer rewords it, and it does not see
through wrapping. Where an error carries the text, match that error with
`errors.Is` or `errors.As`; where this module builds it, the producer
declares a sentinel; where neither holds, one named helper keeps the guess
in one place.

Reported, where `err.Error()` (or a local holding it, never reassigned) is:

- given to `strings.Contains`, `HasPrefix`, `HasSuffix`, `Index` or
  `LastIndex` with a known text as the other argument, or to
  `strings.EqualFold` or `Compare` with a known text on either side;
- compared with `==` or `!=` to a known text;
- switched on;
- matched by `regexp.Match...` or `regexp.Find...` with a constant pattern,
  or by a `*regexp.Regexp` method on a package-level variable.

A known text is a non-empty string constant, named or not, or another
error's text. Each finding names the fix that fits its text, looked for in
this order:

1. **An error carries it**, and the finding names the call to write:
   - it is a sentinel's text, `err.Error() == ErrGone.Error()`;
   - a sentinel of the package has it as its message, or holds it (a text
     of 6 characters or more held by at most three sentinels);
   - an exported sentinel of an imported package has it as its message,
     or is the one that holds it. Both the message and a text looked for
     inside one need three words: "not found" and "already exists" are in
     the messages of many producers, so they name none. errtext exports
     each package's sentinels as an analysis fact, so this covers the
     standard library (`sql.ErrNoRows`, `exec.ErrNotFound`) and your
     dependencies;
   - it is a standard library text no `errors.New` spells (the table
     below): a `syscall.Errno`'s text, or one an `Error` method returns.
2. **This module builds it**: the package, or the one other package of
   its module, that builds an error holding the text with `errors.New`,
   `fmt.Errorf` (its format's literal parts) or an `Error` method. The fix
   is at that producer: a sentinel or error type, returned (wrapped with
   `%w`), matched with `errors.Is` or `errors.As`. The shorter of the text
   and the built part needs three words, and a text two packages build
   names neither.
3. **Nothing carries it**: the check `errtext:fragile`. Another program's
   wording (a database server, a CLI's output, a browser) or a package's
   that has no sentinel cannot be matched any other way, but each copy of
   the match repeats the guess. Put the match in one named helper and call
   that everywhere. When the text is in fact built in this module (a short
   text such as "not found" is not traced), declare a sentinel there
   instead.

A match against another error's text that is not a sentinel's,
`err.Error() == other.Error()`, keeps the general advice: translate the
producer's error once into a sentinel or typed error.

The standard library texts, each matched whole (case aside):

| text | match it with |
|---|---|
| `connection refused` | `errors.Is(err, syscall.ECONNREFUSED)` |
| `connection reset by peer` | `errors.Is(err, syscall.ECONNRESET)` |
| `broken pipe` | `errors.Is(err, syscall.EPIPE)` |
| `no such file or directory`, `file does not exist` | `errors.Is(err, fs.ErrNotExist)` |
| `file exists`, `file already exists` | `errors.Is(err, fs.ErrExist)` |
| `permission denied` | `errors.Is(err, fs.ErrPermission)` |
| `file already closed` | `errors.Is(err, fs.ErrClosed)` |
| `use of closed network connection` | `errors.Is(err, net.ErrClosed)` |
| `i/o timeout` | `var ne net.Error; errors.As(err, &ne) && ne.Timeout()` |
| `context deadline exceeded` | `errors.Is(err, context.DeadlineExceeded)` |
| `context canceled` | `errors.Is(err, context.Canceled)` |
| `EOF` | `errors.Is(err, io.EOF)` |
| `unexpected EOF` | `errors.Is(err, io.ErrUnexpectedEOF)` |

`syscall.Errno` matches the `fs` errors through its `Is` method, and
`i/o timeout` is the text of both a deadline and a dial timeout, which
`net.Error`'s `Timeout` covers.

Not reported:

- a match against a variable or parameter: a file name or a user's search
  looked for in a message says nothing of which error it is;
- a comparison with `""`, which asks whether there is text;
- anything inside an `Error() string` or `String() string` method, which
  builds a value's text and may read a wrapped error's;
- an `Error` method that is not `func() string` on an `error`;
- a match that is a fallback to `errors.Is` or `errors.As` on the same
  error, for a producer that does not wrap: in one `||` chain with it
  (`errors.Is(err, context.Canceled) || strings.Contains(err.Error(),
  "operation was canceled")`), in one `&&` chain with its negation, or in
  the statement right after `if errors.Is(err, X) { return R }` when that
  statement gives the same answer (an `if` that returns `R` too, or, when
  `R` is a bool, a `return`). Locals holding `err.Error()` may sit in
  between;
- a fragile match inside a named helper: a function with an `error`
  parameter and one `bool` result, of at most four statements, the last a
  `return` and the others declarations or `if`s that return. The helper
  is the fix, so a module with one helper and many callers has no finding,
  and one with the match pasted at each site has one per site. A text an
  error carries is still reported there: the helper should call
  `errors.Is`;
- test files and generated files.

## How to fix

An error carries the text: match the error.

```go
// Before
if err != nil && err.Error() == "sql: no rows in result set" {
	return nil, nil
}

// After
if errors.Is(err, sql.ErrNoRows) {
	return nil, nil
}
```

```go
// Before
if strings.Contains(err.Error(), "connection refused") {
	return fmt.Errorf("server not running at %s", url)
}

// After
if errors.Is(err, syscall.ECONNREFUSED) {
	return fmt.Errorf("server not running at %s", url)
}
```

This module builds the text: give it a sentinel where it is built, and
match that.

```go
// Before
func parseSort(v string) (sortKey, error) {
	// ...
	return sortKey{}, errors.New("invalid sort value")
}

	if sortErr.Error() == "invalid sort value" {
		writeError(w, http.StatusBadRequest, sortErr.Error())
	}

// After
var errInvalidSort = errors.New("invalid sort value")

func parseSort(v string) (sortKey, error) {
	// ...
	return sortKey{}, errInvalidSort
}

	if errors.Is(sortErr, errInvalidSort) {
		writeError(w, http.StatusBadRequest, sortErr.Error())
	}
```

### `fragile`

Nothing carries the text. Name the condition once.

```go
// Before: the Redis server's wording, guessed at two call sites.
if err != nil && strings.Contains(err.Error(), "NOGROUP") {
	...
}
if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
	return err
}

// After
// isNoGroup reports whether Redis refused a stream read because the
// consumer group does not exist.
func isNoGroup(err error) bool {
	return err != nil && strings.Contains(err.Error(), "NOGROUP")
}

func isBusyGroup(err error) bool {
	return err != nil && strings.Contains(err.Error(), "BUSYGROUP")
}

if isNoGroup(err) {
	...
}
if err != nil && !isBusyGroup(err) {
	return err
}
```

A producer that wraps for some errors and not for others: check the
identity first and keep the text as its fallback, in one expression.

```go
return errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "operation was canceled")
```

## When an ignore is right

"False positive" alone is not a reason: a text match breaks when the
wording changes and misses a wrapped error, whatever the code around it.
An ignore is right when:

- the text is the payload, not the error's identity: a parser reporting
  the offending field from a third party's message, or a message shown to
  a user after a match elsewhere has classified it (say which);
- a test-support package in non-test files checks an exact message on
  purpose, such as a conformance suite asserting what every backend says.

Prefer `//gosloplint:ignore errtext:fragile <reason>` for the first, so
the ignore names the check it answers.

## dup: one sentinel message in two packages

The check `errtext:dup` reports a package-level sentinel, `var X =
errors.New("msg")` or `fmt.Errorf("msg")` with no other argument, whose
message (case, surrounding space and trailing punctuation aside) an
exported sentinel of another package declares too. `errors.Is` against one
never matches the other, so a caller that checks the one it imports misses
the error the other package returns. It is reported at each such
declaration, naming the others: an unexported copy should return or wrap
the exported one; of two exported ones, keep one. Two unexported sentinels
with one message are not reported: no caller outside their packages can
match either, so only the text repeats. Test files and generated files are
not read.

A package sees only what it imports, and two packages that declare one
message usually import neither, so no analysis pass reports dup. The
command `gosloplint errtext` loads every package at once and does:

```sh
gosloplint errtext ./...
gosloplint errtext -baseline gosloplint-baseline.json ./...
```

It prints `file:line:col: message` and exits 1 on findings, 0 when clean
and 2 on an error. `gosloplint baseline` records its findings as
`errtext:dup`, and `-baseline` holds each package to that count.
`//gosloplint:ignore errtext:dup <reason>` at the declaration suppresses
one; the analyzer accepts that directive and never judges it stale. Like
`gosloplint dupl`, the command is not part of the golangci-lint plugin, so
run it as its own step.

Flags: none. errtext exports one package fact, `Messages` (a package's
exported sentinels and the literal text of the errors it builds), so it
reads the packages a package imports, the standard library included, as
any fact-using analyzer does.
