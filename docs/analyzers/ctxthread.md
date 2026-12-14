# ctxthread

Reports where code does not thread its `context.Context` from the caller. A
context carries the caller's deadline, cancellation and trace; code that
makes its own drops all three without a visible sign, and code that hides one
in a struct or a global, or passes values through it, hides the data flow
from the call site.

Reported:

- a call to `context.Background` or `context.TODO`;
- each use of a package-level variable initialised by one of them;
- a struct field of type `context.Context`, named or embedded;
- a call to `context.WithValue`;
- a call to `Value` on a `context.Context`.

```go
// Bad
type Store struct{ ctx context.Context }

func (s *Store) Load(id string) (*Row, error) {
	return s.db.Query(context.Background(), id)
}

// Good
func (s *Store) Load(ctx context.Context, id string) (*Row, error) {
	return s.db.Query(ctx, id)
}
```

`_test.go` files, package `main` and generated files are skipped: those are
where a context legitimately starts. The context package is matched by its
resolved import, so an aliased import is still caught, and `Value` is matched
on the `context.Context` method, so an unrelated `Value` method is not.

## Another capability

The same rule holds for any value a caller hands down to scope the work it
asks for: a transaction, a session, a tenant handle. Set `-ctxthread.capability`
to its named type and `-ctxthread.openers` to what creates one, and ctxthread
checks that type instead of `context.Context`, reporting in the same files:

- an opener called inside a function that received the capability (a
  parameter of the type or a pointer to it, of the function or of a function
  literal it sits in): a second capability where the one in hand should have
  been used. For a transaction, the inner work commits on its own and escapes
  the caller's;
- any other opener call: a capability created from nothing where one could
  have been received. `-ctxthread.nested-only` turns this off, for a
  capability such as a transaction that many entry points rightly open.

```go
// With -ctxthread.capability=example.com/app/db.Tx
//      -ctxthread.openers=example.com/app/db.DB.Transact -ctxthread.nested-only

func (s *Store) SaveInTx(tx *db.Tx, r Row) error {
	return s.db.Transact(func(inner *db.Tx) error { // reported: tx is in scope
		return inner.Put(r)
	})
}
```

An unnamed or blank capability parameter is not one in hand, so it does not
count. In this mode the context checks (stored in a struct, `WithValue`,
`Value`) do not run. With no `-ctxthread.capability`, ctxthread checks
`context.Context` exactly as above.

Flags (in golangci-lint, the `ctxthread.<flag>` settings):

- `capability` (default empty, meaning `context.Context`): a named type,
  `pkg/path.Type`.
- `openers` (default empty; required with `capability`): comma-separated
  functions and methods that create one, `pkg/path.Func` or
  `pkg/path.Type.Method`.
- `nested-only` (default false): report only an opener called inside a
  function that received the capability.
