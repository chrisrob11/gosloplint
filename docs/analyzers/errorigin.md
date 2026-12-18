# errorigin

Reports an error originated outside the packages allowed to originate errors.
Opt-in: with no `-errorigin.allow` it reports nothing.

A codebase that gives its errors structure (a code, a retry class, a status)
does it in a few packages. An error made anywhere else with `errors.New` or
`fmt.Errorf` has none of it, and reaches the client as an unclassified
failure.

```go
// With -errorigin.allow=internal/errs/..., in internal/api: all reported.
var ErrClosed = errors.New("closed")
return fmt.Errorf("bad page size %d", n)
type pageError struct{ n int }
func (p pageError) Error() string { /* ... */ }

// Not reported.
return fmt.Errorf("load page: %w", err) // wraps a cause
return errs.InvalidArgument("page size", n)
```

Reported, in non-test, non-generated files of packages whose module-relative
directory matches none of the globs:

- a call of `errors.New`;
- a call of `fmt.Errorf` whose format is a constant with no `%w`;
- a package-level type that declares an `Error() string` method itself (on
  the value or the pointer) and has no `Unwrap` method.

A package-level error variable is reported through its initialiser, once.

Not reported: returning, wrapping or joining an error made elsewhere;
`fmt.Errorf` with `%w`; a format that is not constant; a type with an
`Unwrap() error` or `Unwrap() []error` method, which wraps a cause; a type
whose `Error` is promoted from an embedded field; and tests.

Flags:

- `-errorigin.allow` (default empty, meaning off): comma-separated
  module-relative directory globs (whole segments, `/...` for a subtree) where
  errors may originate.
  In golangci-lint it is the `errorigin.allow` setting.

## How to fix

Make the error in the packages allowed to, so it carries the structure they
give errors (a code, a retry class, a status). Each form has its own fix.

### `errors.New` and a constant `fmt.Errorf`

Call the allowed package's constructor for the kind of failure.

```go
// Before, in internal/api
if n > maxPage {
	return fmt.Errorf("bad page size %d", n)
}

// After
if n > maxPage {
	return errs.InvalidArgument("page size", n)
}
```

When the error passes on a failure from below, wrap it with `%w`, which is
not reported: `fmt.Errorf("load page: %w", err)`.

### An error type

Move the type into an allowed package, or replace it with the error that
package builds. A type that wraps a cause, with an `Unwrap` method, is not
reported.

## When an ignore is right

"False positive" alone is not a reason: say why this error must be made
here. The few that hold:

- An interface or protocol you do not own requires a sentinel of its own
  package (`io.EOF`-style), compared by identity.
- The error never leaves the package: it is matched and handled before any
  caller sees it (say where).

If a whole package seems to need it, ask whoever owns the configuration
whether it belongs in `-errorigin.allow`; do not widen it yourself.
