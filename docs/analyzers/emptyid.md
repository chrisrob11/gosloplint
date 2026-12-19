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
  holds it. It is reported where the code shows the empty value is a
  mistake, and the message says what shows it:
  - the function's doc comment says, in one clause, that an empty one is an
    error or not allowed;
  - every caller tests the value first, so the guard answers no call;

  and where an empty value is likely a mistake but nothing proves that no
  caller means one, so the message says what to check:
  - a function beside it returns an error for one: a method of the same
    type with a parameter of the same name, or, between plain functions, a
    parameter named in two words or more (`ledgerID`, not `id`). The other
    function may need an ID where this one has a default (resurrect needs a
    session name, attach takes the last one);
  - the function was asked for an effect and answers that it happened: its
    name opens with save, send, write, publish (the verbs of `no-op`
    below), put, set, add, enforce, authorize, require, or a verb that
    removes (delete, clear, revoke, ...).
- `fail-open`: a guard that returns `true` from a permission check, a
  function whose name starts with Allow, Authorize, Permit, Grant or Can, or
  reads `IsXAllowed`, with one bool result that, if named, is named
  `allowed`, `permitted`, `authorized` or `granted`: an empty ID granted
  access.
- `no-op`: a bare `return` from a function with no results whose name
  promises an effect, opening with save, send, write, publish, store,
  persist, insert, upsert, update, create, post, push, emit, notify,
  upload, commit, record, bind, register, submit, dispatch, deliver or
  broadcast: the call does nothing and its caller, who asked for it done,
  never hears of it.

A guard is silent when all it does is return. One whose body calls
something first (`addExclusion(set, reason)`, `useDefaultTheme()`) does what
the empty value asks for.

Every spelling of the test is read alike: `x == ""` in either order or
against a named empty constant, `len(x) == 0` on a string or a `[]byte` (the
builtin, not a local named `len`), a `case "":` clause, a test joined to
others with `&&` or `||`, and a map entry `m["userID"]`, which is named by
its key. Only a test of a parameter (`id`, `req.UserID`, `m["key"]`) is
read: that is the value a caller can drop.

Not reported, because each is how Go says "nothing to do":

- A test of a value the function computed or loaded itself: a config field,
  a lookup result, an environment variable, the current focus. It is what
  the function found, not what a caller dropped, and empty is often a
  legitimate state of it ("not configured", "nothing focused").
- A nil error from any other function: a lookup, a check or a setup step has
  an answer for an empty value ("nothing found", "nothing to check", "no
  signature chosen"), and nil is how it gives it. An error there breaks the
  callers who leave an optional value out.
- `true` from a bool that is not a grant: a bool named `ok`, `skip` or
  `found`, a filter predicate (`responsesEnumAllowed`), a conservative "may
  be" test (`mayBeIn`), a function with two bool results. Returning false
  there would drop data or break a fallback, not close a hole.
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
  say the ID was empty at no cost, unless its name says it removes on a
  condition (`clearActiveIfMatches`, `deleteIfExists`), or its body takes
  a missing target as done (it reads `http.StatusNotFound`,
  `fs.ErrNotExist`, `apierrors.IsNotFound`): either is idempotent, as
  `os.RemoveAll` on a missing path is.
- A function whose doc comment says what an empty value means: a no-op,
  ignored, legitimate, allowed, off, the default, optional ("Pass an empty
  session id to no-op", "An empty name is allowed: the manager generates
  one", `("" is off)`, "An empty name means that no override was
  requested") or that the step is taken "if requested", "when set" or the
  like, one that says it is best effort, and one whose name starts Try or
  Maybe: both tell the caller
  that an empty input does nothing. A doc that says empty is not allowed,
  or an error, does not count.
- For the core finding, a validator: a function whose name starts
  Validate, Verify or Check with an error as its one result. Its nil says
  "nothing wrong with this value", and an empty value is one it has
  nothing to check in; making it return an error breaks every caller that
  leaves an optional value out.
- For the core finding, a guard joined by `||` to a test of something else
  against a constant (`item.Kind != KindCreate || item.Create == nil ||
  item.Create.Key == ""`): the guard first asks whether the check applies.
- But for `fail-open`, a field that another function of the package also
  tests for emptiness (`tc.workerID != ""`): empty is a state the code
  knows ("no worker started yet").
- For the core finding, a guard the function's own lookup repeats: after
  it, the function looks the value up and returns nil again when nothing
  is found (`lock := locks.Get(tabID); if lock == nil { return nil }`), so
  an empty value would pass the same way.
- A comment that says what the empty value means: one on its own line in
  the guard's body (`// Root node.`), or one right above the guard that
  speaks of the empty value ("an empty id means no assertion available")
  or names the field ("node_name is required ... registered once it is
  scheduled").
- A guard where empty is one of the defaults it names, joined by `||` to a
  test of the same value against a non-empty constant (`name == "" ||
  name == "host"`, `name == "" || name == PresetDefault`).
- A guard joined by `||` to a flag read from a field or a method, negated
  or not (`!settings.PromoteScopeMetadata || scope.name == ""`,
  `!t.passDone.Load() || name == ""`): the call is already a no-op while
  the feature is off or the state not reached. A bare bool parameter
  (`!ok`) is not such a flag. A `fail-open` guard is reported whatever is
  joined to it.
- A guard of tests joined by `&&` that are each an emptiness test
  (`len(vars) == 0 && len(names) == 0 && agentID == ""`): the call has
  nothing to do only when every input is empty.
- For `no-op`: a guard joined by `||` to a test that the payload is empty
  (`text == "" || chatID == ""`), which says there is nothing to send; a
  function whose name promises no effect (a cache's
  `rememberPointerPosition`, a scanner's `forEachIDRef`, an optional
  setting's `ensureLicenseKey`), which has nothing to do for an empty ID;
  a guard that also tests an input
  for `nil` (`t == nil || t.chatID == "" || l.bus == nil`), a guard on
  everything the function cannot work without rather than a lost ID; a
  function that sends in a `select` with a `default`, which
  drops its request when the queue is full by design; one that has stored
  into a field or map entry before the guard, so the guard stops adding
  optional parts of a result it has begun; and a guard on a name (its last
  word `name` or `names`) that the function uses as a map key, a parsed
  name recorded as data.
- A guard joined by `||` to a map lookup keyed by the same ID
  (`id == "" || seen[id]`): an idempotent "nothing left to do", where an
  empty key would only pollute the map.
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
Make it loud where no caller can mean the empty value, and say what empty
means where one can.

A nil error: first read the callers. When each must have an ID, return an
error that names the function and the ID.

```go
// Before: Bind refuses an empty chatID, and Unbind reports it done.
func (r *Routes) Unbind(chatID string) error {
	if chatID == "" {
		return nil
	}
	// ... delete the route
}

// After
func (r *Routes) Unbind(chatID string) error {
	if chatID == "" {
		return errors.New("Unbind: empty chatID")
	}
	// ... delete the route
}
```

When a caller may have none (an optional flag, a field not set yet), an
error would break it. Keep the guard and say so in the doc comment, which
also ends the finding:

```go
// setParent records the issue's parent. An empty parentID is a no-op: most
// issues have none.
func setParent(issueID, parentID string) error {
	if parentID == "" {
		return nil
	}
	// ...
}
```

When the finding says every caller tests the value first, drop the guard:
no call reaches it, and it would hide the next caller that forgets.

### `fail-open`

Deny the empty value, or reject it where it is read so it never reaches
the check. In a rate limiter (the function or its type is named for a
limit, limiter, throttle, rate or bucket), do not flip the guard to
`return false`: that locks out every request whose key is empty. Give the
empty key one shared bucket instead, so those requests are limited
together; the finding says so only for a limiter. A check given an
`http.ResponseWriter` answers the client itself, so a bare `return false`
would leave the request with no response: deny the empty value the way its
other denials do, writing their status (the first `http.Status` of 400 or
more in the function, `http.StatusForbidden` when none) before returning
false.

```go
// Before: a login with no key is never rate limited.
func (l *AttemptLimiter) Allow(key string) (bool, time.Duration) {
	key = strings.TrimSpace(key)
	if key == "" {
		return true, 0
	}
	// ...
}

// After: requests with no key share one bucket, limited like any other.
const anonymousKey = "\x00anonymous"

func (l *AttemptLimiter) Allow(key string) (bool, time.Duration) {
	key = strings.TrimSpace(key)
	if key == "" {
		key = anonymousKey
	}
	// ...
}
```

For an authorization check (`CanEdit(userID)`), reject the request with no
user where it is read (the handler returns 401), so the check never sees an
empty ID.

### `no-op`

Return an error if callers can act on it; log it if they cannot;
or, when an empty ID is a caller's bug, validate it where the ID is read and
drop the guard, so the bug shows instead of vanishing. When a caller may
have no ID, say in the doc comment that an empty one is a no-op. In a rate
limiter, have the method that counts and the one that allows or denies both
use one shared key for the calls with none, or they are never limited:
counting alone does nothing when the check lets an empty key through.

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
  default namespace), or a spec gives it a meaning (an omitted name in a
  grant covers every resource of its kind).

Suppress with `//gosloplint:ignore emptyid <reason>`, or name one check:
`//gosloplint:ignore emptyid:no-op <reason>`.
