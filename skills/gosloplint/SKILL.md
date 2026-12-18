---
name: gosloplint
description: Fix gosloplint findings the way they ask. Use when you run gosloplint (or make slop-check, go vet -vettool=gosloplint, or golangci-lint with the gosloplint plugin), when a lint, CI or pre-commit step reports a gosloplint finding, or before adding a //gosloplint:ignore directive or touching a gosloplint baseline.
---

# gosloplint

gosloplint is a set of guardrails: each finding names code that compiles and
passes its tests but is not a good idea, and says what to write instead. Fix
the code; do not route around the check.

## Loop

1. Run it: `make slop-check` where the repo has that target, else
   `gosloplint ./...` (or the repo's golangci-lint, if it runs the plugin).
2. For each finding, read the message. It starts with the analyzer and,
   for an analyzer of several checks, the check (`ctxthread: struct-field: ...`),
   and it names the fix.
3. When the fix is not obvious, run `gosloplint explain <analyzer>:<check>`
   (`gosloplint explain ctxthread:struct-field`). It prints before/after code
   for that check and the few cases where an ignore is right.
4. Fix the code the way the message says. Rerun until clean.

## Rules

- **An ignore only for a listed reason.** Add
  `//gosloplint:ignore <analyzer>[:<check>] <reason>` only when one of the
  cases under "When an ignore is right" in `gosloplint explain <analyzer>`
  fits, and write that case as the reason, about this code: "the plugin API
  takes a Handler". "false positive", "intentional", "by design", "ok" and
  the like are rejected: the directive suppresses nothing and is reported.
  Every directive is listed for review by `gosloplint ignores`.
- **Never edit or regenerate a baseline** (`gosloplint-baseline.json`,
  `make slop-baseline`, `gosloplint baseline`) to make a check pass unless
  the human asks. A baseline records existing debt; it is not a mute button.
- **Never raise a limit** (`-comment.limits`, `-fileplace.long-lines`,
  `-dupl.min-nodes`, ...) or disable a check to pass. Change the code.
- If a finding looks wrong, fix the code anyway when the message's fix is
  reasonable; otherwise stop and tell the human which finding and why,
  rather than ignoring it.

## Examples

`emptyid`: a guard that turns a missing ID into success.

```go
// Before
if userID == "" {
	return nil
}
// After
if userID == "" {
	return fmt.Errorf("DeleteSessions: empty userID")
}
```

`ctxthread: background-test`: a test making a context from nothing.

```go
// Before
ctx := context.Background()
// After: cancelled when the test ends
ctx := t.Context()
```

`testsleep`: sleeping and hoping the work is done.

```go
// Before
go worker.Run()
time.Sleep(100 * time.Millisecond)
assert.True(t, worker.Done())
// After
go worker.Run()
require.Eventually(t, worker.Done, time.Second, 10*time.Millisecond)
```

`steer: sole-implementation`: a constructor returning an interface only one
type implements.

```go
// Before
func NewCache() Getter { return &memCache{} }
// After: declare Getter where a caller accepts one, once there is a second
func NewCache() *MemCache { return &MemCache{} }
```
