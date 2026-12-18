# testsleep

Reports a call to `time.Sleep` in a `_test.go` file. A test that sleeps to
wait for something is a flaky test: the sleep is too short on a loaded
machine and too long everywhere else, and an agent writing a test reaches for
it first.

Reported:

- a sleep in a test or test helper (the core case, with no category): wait
  for the condition, not for a fixed time;
- `fake-latency`: a sleep inside a fake, that is a method, or an HTTP handler
  or round tripper (a func taking an `*http.Request` or
  `http.ResponseWriter`). Every test that uses the fake waits in real time,
  and the code under test races the fake's clock.

Not reported, because both are already the idiomatic form:

- a sleep in a `testing/synctest` bubble: in a function that uses synctest
  (`synctest.Test`, `synctest.Wait`), including the table funcs such a test
  runs in its bubble, and, in a file that imports synctest, in a helper or
  method rather than a `Test`, `Benchmark` or `Fuzz` function. In a bubble
  `time.Sleep` advances a fake clock: it is instant and deterministic;
- a sleep in a polling loop with a deadline: a `for` loop whose condition,
  post statement or body calls `time.Now`, `time.Since` or `time.Until`,
  receives from a `chan time.Time` (a timer, a ticker, `time.After`), or
  calls a context's `Done` or `Err`. That is a hand-written
  `require.Eventually`. A loop bounded only by a count is still reported:
  its timeout is the count times the sleep, which nobody reads off the code.

The call is resolved through the type checker, so an aliased or dot-imported
`time` is found and a method or local function named `Sleep` is not. Calls in
non-test files are not reported.

## How to fix

The core case. Wait for the thing the sleep hoped for:

```go
// Before: waits a fixed time and hopes the worker is done.
go worker.Run()
time.Sleep(100 * time.Millisecond)
assert.True(t, worker.Done())

// After: waits for the condition, up to a deadline.
go worker.Run()
require.Eventually(t, worker.Done, 5*time.Second, time.Millisecond)

// After: or waits on a signal the code gives.
done := make(chan struct{})
go func() { worker.Run(); close(done) }()
<-done
```

When the delay is the thing under test (a timeout, a TTL, a debounce), run
the test in a synctest bubble, where the sleep costs nothing:

```go
// Before: the test really waits for the lease to expire.
store.Claim("issue-1", ttl)
time.Sleep(ttl + margin)
require.False(t, store.Held("issue-1"))

// After: the bubble's clock jumps past the expiry at once.
synctest.Test(t, func(t *testing.T) {
	store.Claim("issue-1", ttl)
	time.Sleep(ttl + margin)
	synctest.Wait()
	require.False(t, store.Held("issue-1"))
})
```

### `fake-latency`

Make the fake block until the test or the caller lets it go:

```go
// Before: every request to the fake costs a second of wall-clock time.
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	time.Sleep(time.Second)
}))

// After: the handler holds the request until the client gives up, or the
// test releases it.
release := make(chan struct{})
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-release:
	}
}))
defer close(release)

// Before: a fake runner sleeps to look slow.
func (r *slowRunner) Run(ctx context.Context, args []string) error {
	time.Sleep(r.delay)
	return nil
}

// After: it is slow exactly until the test says otherwise.
func (r *slowRunner) Run(ctx context.Context, args []string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-r.release:
		return nil
	}
}
```

## When an ignore is right

A finding is wrong only when the sleep is genuinely the best tool. "False
positive" alone is not a reason. The legitimate ones:

- the delay is under test and synctest cannot run it: real network I/O, a
  subprocess, or a server outside the bubble (a slow write that must still
  succeed against a real socket timeout);
- the test measures wall-clock behaviour on purpose, such as a benchmark of
  a rate limiter.

```go
//gosloplint:ignore testsleep the retry backoff against a real server is what this test measures; synctest cannot run it
time.Sleep(backoff)

//gosloplint:ignore testsleep:fake-latency the real socket's write timeout is under test; synctest cannot fake it
time.Sleep(3 * headerTimeout)
```

A backoff that only runs in-process is not such a case: move it into
`synctest.Test` instead.

Flags: none.
