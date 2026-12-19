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

1. **An error of this module or a dependency carries it**, and the
   finding names the call to write:
   - it is a sentinel's text, `err.Error() == ErrGone.Error()`;
   - a sentinel of the package has it as its message, or holds it (a text
     of 6 characters or more held by at most three sentinels);
   - an exported sentinel of an imported package outside the standard
     library has it as its message, or is the one that holds it. Both the
     message and a text looked for inside one need three words: "not
     found" and "already exists" are in the messages of many producers,
     so they name none. errtext exports each package's sentinels as an
     analysis fact, so this covers your dependencies. A sentinel the
     matching branch itself returns is never named (`if
     strings.Contains(err.Error(), "not found") { return
     ErrMessageNotFound }`): the branch turns another producer's wording
     into that sentinel, so the error it tests is not that sentinel yet.
   - **one error type or sentinel carries it**, in the package or one it
     imports: an error type whose `Error` method spells it (pflag's
     `ValueRequiredError`, "flag needs an argument: --%s"; match it with
     `var target *pflag.ValueRequiredError; errors.As(err, &target)`), or
     a sentinel a call returning an error is given with it
     (`tagged(ErrInvalidProfileName, "profile name cannot contain '..'")`,
     `fmt.Errorf("%w: no such table", ErrSchema)`; match it with
     `errors.Is(err, profiles.ErrInvalidProfileName)`). The text is whole
     words of the carried part, three or more ("already exists" names
     none). A text two carry names neither, nor
     does one the same package also builds a plain error with, which the
     match would miss. `fmt.Errorf` counts only
     with `%w`. A sentinel its package returns with other texts too
     (`ErrBadRequest`, for every request refused) is not named as the
     match, since `errors.Is` would take every one of them for this case:
     keep the text match in one named helper until the case has a sentinel
     of its own, returned beside the wide one (`fmt.Errorf("%w: %w",
     ErrBadRequest, ErrNoProfile)`), or a code in the reply when the error
     comes from another process, as no sentinel crosses that.
2. **This module builds it**: the package, or the one other package of
   its module or of another module of the repository (a main module, or
   one replaced by a directory, as etcd's `tests` module takes `pkg`),
   that builds an error holding the text with `errors.New`,
   `fmt.Errorf` (its format's literal parts), a function that passes its
   first parameter on to one of those as the message or format (a wrapper
   such as `errfmt.Errorf(format string, a ...any) error`, exported as the
   fact `Builder`), any other call returning an error that is given the
   text as a string constant (`plainError("budget_exhausted")`,
   `pkgerrors.Wrap(err, "open config")`), or an `Error` method. The fix is
   at that producer: a sentinel or error type, returned (wrapped with
   `%w`), matched with `errors.Is` or `errors.As`. One literal must hold
   the whole text, of three words or more ("file not found: %s" says
   nothing of a match on "executable file not found"), or open the text,
   which goes on into the value formatted after it ("key not found:
   repo_id" of "key not found: %s"), unless the two are one code of 6
   characters or more, a word joined by `_`, `-`, `.` or `/`
   (`external_read_budget_exhausted`; a plain word such as "removing" is
   not one), and a text two packages build names neither. In the package that
   matches, a text of four letters or more that is whole words of a
   format with verbs it builds counts too: `"exceeds"` and `"limit"` of
   `fmt.Errorf("archive exceeds %d MiB limit", n)`, an error no sentinel
   can be. Three things must hold before a finding says this module builds
   the text, as a sentinel nobody returns never matches:
   - the error was not last set by a call into another module, unless that
     call runs this module's code (an interface method, a function taking a
     func, `Execute`, `Wait` or `Do`);
   - a text of one or two words ("not found", "string") is many producers'
     words, so it counts only when every function the error may come from
     (the call that set it, or for a parameter each caller's) builds it,
     when the whole text is compared, when it is a code, or when it is the
     whole message of a sentinel here and not a stock phrase;
   - the branch does not return a sentinel of the same words.

   Where the call that set the error is not shown to reach that producer (a
   parameter some caller fills from a subprocess, a func value), the
   finding says so: "does not exist" is also what the OS and `docker
   compose` say, and `errors.Is` against the new sentinel misses theirs.
   Declare the sentinel, and keep the text match beside it in one `||`
   chain, which errtext reads as a fallback and does not report.

   A producer in this module comes before the standard library:
   the package's own "workspace %d out of range" is what a match of "out
   of range" reads, not `strconv.ErrRange`.
3. **An AWS error code**: the package imports an AWS SDK v2 service client
   (a path under `github.com/aws/aws-sdk-go-v2/service/`) or
   `github.com/aws/smithy-go`, and the text is one CamelCase word, as AWS
   spells its codes (`ExpiredToken`, `InvalidGrantException`). The SDK's
   errors carry the code in `smithy.APIError`, which `errors.As` reaches
   through any wrapping: `var ae smithy.APIError; errors.As(err, &ae) &&
   ae.ErrorCode() == "ExpiredToken"`, from `github.com/aws/smithy-go`. A
   package that only loads AWS config and reaches AWS through another SDK
   (`anthropic-sdk-go`'s Bedrock middleware) gets that SDK's error type,
   which `smithy.APIError` misses.
4. **A client library's predicate reports it**: the error was last set by
   a call into the Kubernetes client (a package under `k8s.io/`, or a
   package of this module that imports one) or the Docker client
   (`github.com/docker/docker/client`, `github.com/moby/moby/client`, or a
   package that imports it), and the text is a case the library's
   predicate reports through any wrapping, alone or after the `"` or `is`
   the library writes before it (`pods "x" is forbidden`; "executable file
   not found" is another program's):

   | client | text | match it with |
   |---|---|---|
   | Kubernetes | `not found` | `apierrors.IsNotFound(err)` |
   | Kubernetes | `already exists` | `apierrors.IsAlreadyExists(err)` |
   | Kubernetes | `forbidden` | `apierrors.IsForbidden(err)` |
   | Kubernetes | `the object has been modified` | `apierrors.IsConflict(err)` |
   | Kubernetes | `unauthorized` | `apierrors.IsUnauthorized(err)` |
   | Docker | `Cannot connect to the Docker daemon`, `Is the docker daemon running` | `client.IsErrConnectionFailed(err)` |

   `apierrors` is `k8s.io/apimachinery/pkg/api/errors`. When the package
   called builds errors with the text itself (`fmt.Errorf("forbidden:
   pods")` after its own access check) and hands back the library's too,
   the predicate alone misses its own: declare a sentinel there, and match
   either one.
5. **The standard library carries it**: an exported sentinel of a
   standard library package whose whole message the text is
   (`sql.ErrNoRows` for "sql: no rows in result set"), or its message
   after the package's `sql: ` prefix when the text has four words or
   more ("no rows in result set"); or a standard library text no
   `errors.New` spells (the table below), a `syscall.Errno`'s text or one
   an `Error` method returns. A part of a message names none: "out of
   range" is in `strconv.ErrRange`'s "value out of range", and in many
   other producers' words.
6. **Nothing carries it**: the check `errtext:fragile`. Another program's
   wording (a database server, a CLI's output, a browser) or a package's
   that has no sentinel cannot be matched any other way, but each copy of
   the match repeats the guess. First look at the producer's error type: an
   API client's often has a code or status that says the same, and
   `errors.As` reaches it. Otherwise put the match in one named helper and
   call that everywhere. When the text is in fact built in this module (a
   short text such as "not found" is traced only through this package's own
   functions), declare a sentinel there instead. Three texts name the type to
   match, though a subprocess prints them too: `exit status 1` is
   `*exec.ExitError` with `ExitCode() == 1` (a search for the text also
   finds "exit status 128"), and `no such host` is `*net.DNSError` with
   `IsNotFound`, and `executable file not found` is `exec.ErrNotFound`
   where this process starts the program, but only a text where a container
   runtime or a remote shell reports it. `errors.As` finds either only where the producer wraps the
   cause with `%w`.

The standard library texts, each matched whole (case aside):

| text | match it with |
|---|---|
| `connection refused` | `errors.Is(err, syscall.ECONNREFUSED)` |
| `connection reset by peer` | `errors.Is(err, syscall.ECONNRESET)` |
| `input/output error` | `errors.Is(err, syscall.EIO)` |
| `broken pipe` | `errors.Is(err, syscall.EPIPE)` |
| `no such file or directory`, `no such file`, `file does not exist` | `errors.Is(err, fs.ErrNotExist)` |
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
`net.Error`'s `Timeout` covers. Other programs print the operating system's
texts too, and an error built from a subprocess's output wraps no
`syscall.Errno`: for those the finding says to keep the text match beside
the new one. A search for `EOF` inside the text
(`strings.Contains(err.Error(), "EOF")`) is read as `io.EOF` only when a
read (`Read`, `ReadString`, `Recv`, `Decode`, `Next`, `Scan`, `Copy`) last
set the error: "unexpected EOF" in a template parser's message is part of
its text, not `io.EOF`, and `errors.Is` would never find it.

Not reported:

- a match against a variable or parameter: a file name or a user's search
  looked for in a message says nothing of which error it is;
- a comparison with `""`, which asks whether there is text;
- a match against a single character or markup alone
  (`strings.Contains(message, "<")`), which asks what the text looks
  like, not which error it is;
- two errors' texts compared with each other, `e.Err.Error() !=
  o.Err.Error()`, when neither is a package-level sentinel's: merging or
  deduplicating two errors by their text names no error to match with
  `errors.Is`;
- a regexp that pulls pieces out of the text or finds where they lie,
  `FindAll...`, `Find...Submatch...` or `Find...Index`
  (`verifyDirRe.FindAllStringSubmatch(err.Error(), -1)` for the paths a
  tool reports): it reads data from the message, it does not decide which
  error it is;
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
- a fragile match inside a named helper: a function that takes an `error`
  (or a slice of them), returns an answer, and does nothing but decide. The
  answer is a `bool`, a string, a named reason, an error that explains the
  first, or a value and a `bool`; a bare number is a status its caller
  decides on, and does not count. Deciding is when more than two in three of
  its branches ask what the error is (its text, `errors.Is` or `As`, `nil`,
  or another helper given it), it loops over nothing but the errors it is
  given, has no `go`, `defer`, `select` or func literal, and makes at most
  two calls for their effect. The helper is the fix, so a
  module with one helper and many callers has no finding, and one with
  the match pasted at each site has one per site. A text an error carries
  is still reported there: the helper should call `errors.Is`;
- a fragile match against named constants of the package alone,
  `err.Error() == errRemoteReadOnly`: the wording is declared once, as
  the messages a remote sends over the wire, which no type survives, are
  shared by the code that sends and the code that matches them. A
  constant of another package is that package's wording, and its match is
  reported: that package should carry it in a sentinel;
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

An AWS error code: match the code the SDK's error carries.

```go
// Before
case strings.Contains(msg, "ExpiredTokenException"):
	return fmt.Errorf("credentials expired: %w", err)

// After
var ae smithy.APIError
if errors.As(err, &ae) && ae.ErrorCode() == "ExpiredTokenException" {
	return fmt.Errorf("credentials expired: %w", err)
}
```

### `fragile`: a match on a text no error carries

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

A helper may return more than a bool: a hint for the text, or a value and
whether it matched. Its body is then the match, nothing else:

```go
// chartRefusal returns the chart's own explanation when Helm's validation
// refused the release's values.
func chartRefusal(err error) (string, bool) {
	m := chartValidation.FindStringSubmatch(err.Error())
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}
```

An error from the Kubernetes API or the Docker client is not fragile: the
library's predicate reports the case through any wrapping.

```go
// Before
if err := k8s.SetCronJobSuspend(ctx, ns, name, true); err != nil {
	if strings.Contains(err.Error(), "not found") {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
}

// After
if err := k8s.SetCronJobSuspend(ctx, ns, name, true); err != nil {
	if apierrors.IsNotFound(err) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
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
the exported one, unless the exported one's package imports its own, which
would be an import cycle: then export this one for that package to return.
Of two exported ones, keep the one in the package the other already
imports, directly or not. When neither imports the other, having one return
the other's would tie two siblings together: declare it once in a package
both already import themselves, up to three of which the finding names, the
one they sit under in the tree first (`internal/storage` for
`internal/storage/uow` and `internal/storage/dolt`), or in a new one. A stock phrase
that names no subject ("not found", "already exists") may be two
conditions: if it is, the fix is to have each message name its own. Two
unexported sentinels
with one message are not reported: no caller outside their packages can
match either, so only the text repeats. For a generic message, four words
or fewer ("invalid size", "not found"), two more cases are not reported:

- an unexported sentinel against an exported one its errors never meet:
  neither package imports the other, directly or not, and no package that
  matches the exported one with `errors.Is` imports the unexported one's
  package. Each says the same short thing on its own;
- two exported sentinels of public packages (no `internal` element in
  either path) that no package matches together with `errors.Is`, or whose
  message is a stock phrase: `storage.ErrNotFound` (no such series) and
  `tsdb/record.ErrNotFound` (no checkpoint) of one library each say "not
  found" as their own package's API, and merging them breaks their callers
  for no gain. With a message that says more, once one package matches
  both, its callers mix them, and they are reported.

Exported sentinels of one message in `internal` packages are reported
whoever matches them: one module owns them all, and a caller that holds
one never matches the others. Test files and generated files are not
read.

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

Flags: none. errtext exports a package fact, `Messages` (a package's
exported sentinels and the literal text of the errors it builds), and an
object fact, `Builder`, on each function that builds an error from its
first parameter, so it reads the packages a package imports, the standard
library included, as any fact-using analyzer does.
