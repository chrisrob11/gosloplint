# errtext

Reports, in non-test code, a decision taken on an error's message text.
The text changes the day the producer rewords it, and it does not see
through wrapping. The fix is at the boundary: the package that owns the
producer translates its error once into a sentinel or a typed error, and
every consumer matches it with `errors.Is` or `errors.As`.

Reported, where `err.Error()` (or a local holding it, never reassigned) is:

- given to `strings.Contains`, `HasPrefix`, `HasSuffix`, `Index` or
  `LastIndex` with a known text as the other argument, or to
  `strings.EqualFold` or `Compare` with a known text on either side;
- compared with `==` or `!=` to a known text;
- switched on;
- matched by `regexp.Match...` or `regexp.Find...` with a constant pattern,
  or by a `*regexp.Regexp` method on a package-level variable.

A known text is a non-empty string constant, named or not, or another
error's text. When it is a sentinel's text (`err.Error() ==
ErrGone.Error()`), or a sentinel of the same package carries it as its
message (or holds it, for a text of 6 characters or more held by at most
three sentinels), the finding names that sentinel and the `errors.Is` call
to write instead.

```go
// Bad: breaks when the driver rewords the message, and on a wrapped error.
func retryable(err error) bool {
	return strings.Contains(err.Error(), "connection reset")
}

// Good: the package that wraps the driver translates once ...
var ErrConnReset = errors.New("connection reset")

func (c *conn) read() error {
	if err := c.raw.Read(); errors.Is(err, syscall.ECONNRESET) {
		return fmt.Errorf("read: %w", ErrConnReset)
	}
	// ...
}

// ... and every consumer matches the sentinel.
func retryable(err error) bool {
	return errors.Is(err, ErrConnReset)
}
```

Not reported:

- a match against a variable or parameter: a file name or a user's search
  looked for in a message says nothing of which error it is;
- a comparison with `""`, which asks whether there is text;
- anything inside an `Error() string` or `String() string` method, which
  builds a value's text and may read a wrapped error's;
- an `Error` method that is not `func() string` on an `error`;
- test files and generated files.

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

errtext has no flags.
