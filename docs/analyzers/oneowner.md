# oneowner

Reports a decision made outside the package that owns it. Opt-in: with no
rules it reports nothing.

Some values mean something to one package only: an error code's retry class,
a status's next state, a protocol's raw numbers. When other packages branch on
them too, the meaning is decided in several places that drift apart, and a new
value is handled in some and not others. The owner should answer the question,
and everyone else should ask it.

```go
// With the rule type=example.com/app/errs.Code owners=internal/errs/...

// Bad, in internal/api: api decides what a code means.
switch e.Code { // reported
case errs.Conflict, errs.Timeout:
	return retry()
}

// Good: errs answers.
if errs.Retryable(e.Code) {
	return retry()
}
```

Each rule names one decision form and its owners, module-relative directory
globs of whole segments (`/...` for a subtree):

- `type`: a named type, `pkg/path.Type`. The decision is a `switch` whose tag
  is of that type with a constant case, or an `==` or `!=` between a value of
  the type and a constant. The package declaring the type is always an owner.
- `ints` and `subject`: raw integers. The decision is an `==` or `!=` between a
  constant integer in the set and an expression whose name ends in the
  camelCase or snake_case word `subject` (`code`, `errCode`, `err.Code()`), or
  a `switch` on such an expression with a case in the set. The subject keeps
  numbers that merely equal a code (an OID, a port) out.

Reported: each decision a rule describes, in non-test, non-generated files of
packages outside its owners. Not reported: tests, which assert on values
rather than decide with them; a comparison of two variables; passing or
storing a constant; a table (map or slice literal) of the values; a type
switch.

Flags:

- `-oneowner.rules` (default empty): rules separated by `;`, each of
  space-separated `key=value` fields, lists comma-separated:
  `type=example.com/app/errs.Code owners=internal/errs/...;ints=1007,1020 subject=code owners=internal/store/...`.
  In golangci-lint it is the `oneowner.rules` setting, a list of
  `{type, ints, subject, owners}`.

## How to fix

Move the decision into the owner package, as a function that answers the
question, and call it. A new value is then handled in one place.

### A switch or comparison on the owner's type

```go
// Before, in internal/api: api decides what a code means.
switch e.Code {
case errs.Conflict, errs.Timeout:
	return retry()
}

// After, in internal/errs
func Retryable(c Code) bool { return c == Conflict || c == Timeout }

// and in internal/api
if errs.Retryable(e.Code) {
	return retry()
}
```

### A comparison on raw codes

Ask the owner package to name what the number means, and call that.

```go
// Before, in internal/api
if code == 1020 {
	return conflict()
}

// After
if store.IsConflict(code) {
	return conflict()
}
```

## When an ignore is right

"False positive" alone is not a reason: say why this package must decide.
The few that hold:

- The code translates the owner's values to another system's, one to one
  (an HTTP status for each code), and a table is not possible; better still,
  put the table in the owner.
- A tool or adapter that must decide by value and cannot import the owner
  without a cycle (say which cycle).

If a whole package seems to need it, ask whoever owns the configuration
whether it belongs among the rule's owners; do not widen it yourself.
