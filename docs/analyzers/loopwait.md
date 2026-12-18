# loopwait

Reports a future created and waited on in the same loop iteration: the N+1
shape. A client whose reads return futures (`tr.Get(k)` starts the read,
`.Get()` waits for it) can issue every read of a loop before waiting on any,
so they share one round trip. `tr.Get(k).Get()` inside the loop waits on each
before issuing the next: one round trip per item.

```go
// Bad: N round trips.
for i, k := range keys {
	vals[i] = tr.Get(k).MustGet() // reported
}

// Good: issue every read, then wait.
futures := make([]Future, len(keys))
for i, k := range keys {
	futures[i] = tr.Get(k)
}
for i, f := range futures {
	vals[i] = f.MustGet()
}
```

Reported, in non-test, non-generated files:

- `X.C(args).R()` inside a `for` or `range` body, where `C` is a create method
  called with at least one argument and `R` a resolve method called with none;
- inside a loop body, a call to a function or method of the same package whose
  body does that outside any loop of its own: the N+1 one call away. One level
  is followed, and the callee is resolved by object, never by name.

Not reported: a future created in the loop and waited on after it; a read and
wait outside any loop; anything inside a function literal in the loop (a
goroutine or callback may run later or concurrently); a nested loop's hit more
than once. A read whose key depends on the previous iteration's result is
genuinely sequential: suppress it with `//gosloplint:ignore loopwait <reason>`.

Flags (an entry is a method name, or `pkg/path.Type.Method` to match only
that one):

- `-loopwait.create` (default `Get`): methods that start a read and return its
  future. In golangci-lint it is the `loopwait.create` setting.
- `-loopwait.resolve` (default `Get,MustGet`): methods that wait on a future.
  In golangci-lint it is the `loopwait.resolve` setting.

## How to fix

Issue every read before waiting on any: create the futures in one loop and
resolve them in a second, so the reads share one round trip.

### A read and wait in the loop

```go
// Before: one round trip per key.
for i, k := range keys {
	vals[i] = tr.Get(k).MustGet()
}

// After
futures := make([]Future, len(keys))
for i, k := range keys {
	futures[i] = tr.Get(k)
}
for i, f := range futures {
	vals[i] = f.MustGet()
}
```

### A call that reads and waits, once per iteration

Split the helper: one function that starts the read and returns the future,
called in the first loop, and the wait in the second. Or pass the helper
what it reads, read in bulk by the caller.

```go
// Before: loadUser waits on tr.Get(userKey(id)) inside.
for _, id := range ids {
	users = append(users, loadUser(tr, id))
}

// After
futures := make([]Future, len(ids))
for i, id := range ids {
	futures[i] = tr.Get(userKey(id))
}
for _, f := range futures {
	users = append(users, decodeUser(f.MustGet()))
}
```

## When an ignore is right

"False positive" alone is not a reason. The case that holds: the reads are
genuinely sequential, each key depending on the value the previous read
returned (walking a linked list, following a pointer chain). Say what each
key depends on: `//gosloplint:ignore loopwait each key is the previous
value's next pointer`.
