# only

Enforces containment declared in the code, next to the symbol it restricts,
instead of in linter configuration. A directive in a declaration's doc
comment names the directories allowed to use the symbol:

```go
// ClearRange deletes every key in r, unpaced. Only the store and its
// migration tool may call it.
//
//gosloplint:only internal/store/... cmd/migrate
func ClearRange(r Range) { /* ... */ }

// Root addresses the whole keyspace. Only the store may take or return one.
//
//gosloplint:confine internal/store/...
type Root struct{ /* ... */ }
```

```go
// In internal/api: both reported.
store.ClearRange(r)          // store.ClearRange may be referenced only from internal/store/..., cmd/migrate
func handle(root store.Root) // store.Root may appear in a signature only in internal/store/...
```

The restriction lives with the symbol, so a reader sees it where the symbol
is declared, it moves with the symbol, and nothing has to be kept in step in
a config file. It is the in-code alternative to a `forbidigo` rule.

## //gosloplint:only

On a func, method, type, var or const declaration, or on a method of an
interface type. Reported: each reference to the symbol from a package whose
directory matches none of the globs. A reference is anything the type checker
resolves to the symbol, so a method called through an interface value,
promoted through an embedded field, or taken as a method value is caught,
under any import name. Restricting an interface's method restricts every
call made through that interface. Test files are checked like any other.

A decorator implementing the interface has to forward to the method it
wraps, so a forward is not reported: inside a method with the restricted
method's name and an identical signature, a call of the restricted method on
the receiver or on a field or embedded field of it. The wrapper's own method
takes on the restriction instead, so its callers in other packages are
judged by the same globs. Anything else the wrapper references is still
checked.

## //gosloplint:confine

On a type. Reported: the type named in a declaration's signature (a func or
method's receiver, parameters or results, a struct field or interface method
of a type declaration, or an alias) in a package whose directory matches none
of the globs. A local variable of the type is not reported: confine keeps a
capability out of APIs, so it cannot spread by being passed along, without
stopping code from using one it was handed.

## Globs

Globs are directories relative to the module root, matched by whole path
segments: `internal/store` matches that directory only (never
`internal/storefront`), `*` matches one segment, and a final `/...` matches
the directory and everything below it. The module root is `.`.

The declaring package's own directory is always allowed, its tests and
external test package included. A package of another module is outside every
glob.

A directive with no globs or a malformed glob, `confine` on something other
than a type, and either directive where it restricts nothing (a struct field,
a declaration of several names, a comment inside a function) are reported
where they are written: a directive that silently does nothing is worse than
none.

Flags: none. The analyzer exports a fact for each annotated symbol, so it
sees directives in every package it analyzes, dependencies included.

## How to fix

The directive on the symbol is the design: only the directories it names may
use it. Follow it rather than widening it.

### `//gosloplint:only`

Call what the allowed packages export for this, or move the code that needs
the symbol into one of them.

```go
// Before, in internal/api: clears a range directly.
store.ClearRange(r)

// After: the store exposes the operation callers may use.
if err := store.DeleteTenant(ctx, tenantID); err != nil {
	return err
}
```

### `//gosloplint:confine`

Keep the type out of the signature: take or return what the confining
package gives instead, such as an ID or a narrower handle, and let the
confined type stay inside.

```go
// Before, in internal/api
func handle(root store.Root) error

// After
func handle(tenantID string) error
```

### A misplaced or malformed directive

Put the directive alone in the doc comment of the one declaration it
restricts, with at least one directory glob, and `confine` only on a type.

## When an ignore is right

"False positive" alone is not a reason. The restriction is declared by the
code's own authors, so the right change is usually to the directive, made
by whoever owns the symbol: add the directory to its globs, saying why in
the symbol's doc. An ignore at a single use is right only for a one-off
that will go away, such as a migration (say which and when).
