# testsleep

Reports a call to `time.Sleep` in a `_test.go` file. A test that sleeps to
wait for something is a flaky test: the sleep is too short on a loaded
machine and too long everywhere else, and an agent writing a test reaches for
it first. Poll the condition with a deadline instead, or inject a clock.

```go
// Bad: waits a fixed time and hopes.
go worker.Run()
time.Sleep(100 * time.Millisecond)
assert.True(t, worker.Done())

// Good: waits for the condition, up to a deadline.
require.Eventually(t, worker.Done, 5*time.Second, time.Millisecond)
```

The call is resolved through the type checker, so an aliased or dot-imported
`time` is found and a method or local function named `Sleep` is not. Calls in
non-test files are not reported.

A sleep that is itself the thing under test (a timeout, a rate limit) is
suppressed where it is, with a reason:

```go
//gosloplint:ignore testsleep the retry backoff is what this test measures
time.Sleep(backoff)
```

Flags: none.
