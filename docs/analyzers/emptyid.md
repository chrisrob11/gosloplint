# emptyid

Reports a guard on an empty ID that turns a dropped ID into silent success.
An empty ID means two things that look the same at the guard: "absent,
nothing to do" and "a caller dropped it". A guard that leaves quietly turns
the second into the first, so a mis-addressed operation reports success, and
the missing value surfaces far from where it was lost.

Reported:

- A guard that returns a nil error, in a function with an error result
  (`return nil`, `return nil, nil`): an empty ID reported as success. This is
  the core finding and has no category, so a baseline's `emptyid` count
  holds it.
- `fail-open`: a guard that returns `true` from a permission check, a
  function whose name starts with Allow, Can, May, Check, Authorize, Verify,
  Valid, Validate or Permit, holds Allowed, Permitted, Authorized, Granted or
  Ok, or whose bool result is named `ok` or `allowed`: an empty ID granted
  access.
- `no-op`: a bare `return` from a function with no results: the call does
  nothing and its caller never hears of it.

Every spelling of the test is read alike: `x == ""` in either order or
against a named empty constant, `len(x) == 0` on a string or a `[]byte` (the
builtin, not a local named `len`), a `case "":` clause, a test joined to
others with `&&` or `||`, and a map entry `m["userID"]`, which is named by
its key.

Not reported, because each is how Go says "nothing to do":

- `continue`: filtering empty entries out of data is what a loop over input
  is for.
- `return nil` for a pointer, map, slice or interface with no error result:
  nil means absent, as a lookup that finds nothing returns.
- `len(ids) == 0` on a slice or map of IDs: an empty list is nothing to do.
- A guard inside a function literal: it is nearly always a callback (an
  event listener, a visitor, a walk func), where returning early skips one
  item the way `continue` does.
- A bare `return` from a function whose name says it removes (Clear,
  Remove, Delete, Release, Revoke, Invalidate, Forget, Unbind, Reset, ...):
  removing what was never stored is rightly nothing to do, as `delete` on a
  missing map key is. One with an error result is still reported: it can
  say the ID was empty at no cost.
- A bare `return` from a function with named results.
- A body that reports before it leaves: a log or print call (`slog.Debug`,
  `log.Printf`, `fmt.Fprintf`, `s.logger.Info`), an error built or wrapped,
  a panic, a call handed or made on an `http.ResponseWriter` (`http.Error`,
  `writeJSON(w, 400, ...)`), a send on a channel, or an assignment to an
  error (`err = ...`, `r.finalError = ...`).
- A guard with an `else`, and a body that returns any other value.

`_test.go` files are skipped.

What counts as an ID is the last camelCase or snake_case word of the
expression's name, matched case-insensitively against a suffix list. Matching
whole words keeps `valid` and `grid` out, while `userID`, `userIDs`,
`order_id` and `sessionKey` match.

Flags:

- `-emptyid.suffixes` (default `id,ids,key,keys,name`): comma-separated final
  name words that mark an identifier. Setting it replaces the default list.
  Add your own domain's addressing words, for example
  `-emptyid.suffixes=id,ids,key,ref,prefix,bucket`.
  In golangci-lint it is the `emptyid.suffixes` setting.

## How to fix

The guard is usually right to exist; what is wrong is that it is quiet.
Make it loud, or move the check to where the ID is read.

A nil error: return an error that names the function and the ID.

```go
// Before: a tab with no ID skips the lease check, so anyone may drive it.
func (h *Handlers) enforceTabLease(tabID, owner string) error {
	if tabID == "" {
		return nil
	}
	// ... check the lease
}

// After
func (h *Handlers) enforceTabLease(tabID, owner string) error {
	if tabID == "" {
		return errors.New("enforceTabLease: empty tabID")
	}
	// ... check the lease
}
```

### `fail-open`

Deny, or return an error beside the bool.

```go
// Before: a login with no key is never rate limited.
func (l *AttemptLimiter) Allow(key string) (bool, time.Duration) {
	key = strings.TrimSpace(key)
	if key == "" {
		return true, 0
	}
	// ...
}

// After
func (l *AttemptLimiter) Allow(key string) (bool, time.Duration) {
	key = strings.TrimSpace(key)
	if key == "" {
		return false, 0
	}
	// ...
}
```

### `no-op`

Return an error if callers can act on it; log it if they cannot;
or, when an empty ID is a caller's bug, validate it where the ID is read and
drop the guard, so the bug shows instead of vanishing.

```go
// Before: a session bound with no ID is dropped, and the caller believes
// the binding exists.
func (b *Bindings) BindSession(sessionID, instanceID string) {
	if sessionID == "" || instanceID == "" {
		return
	}
	b.m[sessionID] = instanceID
}

// After
func (b *Bindings) BindSession(sessionID, instanceID string) error {
	if sessionID == "" || instanceID == "" {
		return fmt.Errorf("BindSession: empty id (session %q, instance %q)", sessionID, instanceID)
	}
	b.m[sessionID] = instanceID
	return nil
}
```

## When an ignore is right

"False positive" alone is not a reason: say why an empty ID is a real,
expected value here. The few that hold:

- The empty value is a documented "not configured" state that turns a
  feature off, and nothing downstream needs to know (an optional key read
  from the environment).
- An interface or callback signature you do not own fixes the result type,
  so there is no error to return and nowhere to log.
- An empty ID is a valid key of its own in this domain (a root node, a
  default namespace).

Suppress with `//gosloplint:ignore emptyid <reason>`, or name one check:
`//gosloplint:ignore emptyid:no-op <reason>`.
