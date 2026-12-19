# testsleep

Reports a call to `time.Sleep` in a `_test.go` file. A test that sleeps to
wait for something is a flaky test: the sleep is too short on a loaded
machine and too long everywhere else, and an agent writing a test reaches for
it first.

Reported, each under the check whose fix fits it:

- `poll`: a sleep in a retry loop with neither a deadline nor a count that
  waits for a condition (`for !ready() { ... }`,
  `for { if ready() { break } ... }`). When the condition never holds, the
  test hangs until `go test`'s timeout kills it, with no message saying
  what it waited for. In a goroutine the test started, `t.Fatal` cannot end
  the loop (it must run on the test's goroutine), so the message says to
  report through a channel instead. Reading a count and returning once it is
  over a bound (`n := rows(); if n > 0 { return }`) is the same loop, and so
  is an endless loop whose body ends in a `break` or a `return`: each pass
  is a try, and the sleep its back-off. A loop draining its own data
  (`for len(b) > 0`) or running until a stop channel paces work instead,
  and is the core case;
- `wait`: a sleep after the function started a goroutine, waiting a fixed
  time for that goroutine's result. A goroutine the function has already
  joined (a `Wait()` call, or a receive `<-done` as a statement, after the
  last `go`) is not what the sleep waits for, and the sleep is judged as
  if no goroutine were started. One the function waits for further down,
  after a step of its own (`time.Sleep(d); cancel(); <-done`), has a message
  of its own: the sleep makes the two overlap, so a wait for the goroutine's
  end in its place would end the overlap or hang. Also a sleep between `x.Start...()` and
  `x.Stop()` or `x.Close()` on one receiver, the last two statements of
  their block: a smoke test that the two
  run, which the sleep makes no surer (drop it, or wait on a signal the
  work gives and assert on it);
- `fake-latency`: a sleep inside a fake, that is a method, or an HTTP handler
  or round tripper (a func taking an `*http.Request` or
  `http.ResponseWriter`). Every test that uses the fake waits in real time,
  and the code under test races the fake's clock. A method of a test
  harness (a type holding a `*testing.T`) drives the code under test rather
  than standing in for a dependency, so it is not a fake. A function
  literal taking a `context.Context` and returning a result, handed to the
  code under test rather than called or started by the test, is a fake
  handler too (`handler := func(ctx context.Context, req any) (any,
  error)`), and so is a hook: a function literal the test sets on a field or
  variable of the code under test or of a fake, or passes to the code
  (`sweeper.Before = func() { ... }`). A method or literal given a
  `*testing.T` is the test's own, not a fake. Also, wherever it sits, a
  sleep that is the scenario: one whose
  duration names a TTL, a timeout, a deadline, an expiry or a lease
  (`time.Sleep(ttl + 1500*time.Millisecond)`), or one that
  uses up half or more of the last `context.WithTimeout` set before it in
  the same function, both constants. A timeout that another package declares
  (`testutil.ApplyTimeout`), or a sleep whose comment says it waits for
  something ("wait for the config to apply"), is not such a scenario. Under a longer timeout, a bound on
  the whole test, the sleep waits for something else and is judged as any
  other;
- `timestamp`: a sleep of a constant 10ms or less in straight-line test
  code (no loop around it, not in a goroutine). Too short to wait for
  anything real, it only lets the clock tick so two timestamps differ. A
  constant sleep of just over one second, 1.5 at most, is told it lets a
  clock of one-second resolution tick (an mtime, a `DATETIME` column, Unix
  seconds) when a comment on it, or on another sleep as long in the same
  test, says so (resolution, granular, mtime, timestamp, creation time) or it sits between statements making an
  `older` and a `newer` value. A sleep of 100ms at most right before the
  test writes a file is told to set the mtime with `os.Chtimes`. Any other
  sleep of a second is the core case;
- `window`: a sleep before a check that passes while nothing has happened:
  within the four statements after it, an atomic count that fails the test
  when it is not 0 or over a bound, an atomic flag that fails it when set,
  a count whose failure says that no more should have come ("want only 1",
  "still", "no second"), or a `select` that fails it when a channel delivers and goes on by
  `default`. Polling such a check would pass at once, and on a slow machine
  the sleep passes whatever the code does;
- a sleep that opens a goroutine and puts off one call
  (`go func() { time.Sleep(d); cancel() }()`), in the core case: call it from
  a point the code reaches mid-wait, or give the code a context with a
  timeout;
- a sleep that spaces the passes of a counted loop, in the core case: the
  message says what to do when a pass needs what the last one caused, when
  the passes only need times that differ, and when the pace is the scenario
  (faults on a schedule), which may stay;
- any other sleep in a test or test helper (the core case, with no
  category): wait for the condition, not for a fixed time. One that is the
  last statement of a test, with nothing checked after it, is told to wait
  for what it lets end, or to go.

`synctest` is offered only where it can work as far as the package shows:
the file's Go version (its build constraint's, else `go.mod`'s) is 1.25 or
later, the file is no integration or end-to-end test by its directory or
name, and neither the test nor a test helper it calls opens a socket, runs a
process or opens a database. Nor is it offered in a package whose own code
dials out or runs a process: the fakes it would need first are a larger
change than the fix the message opens with. Each offer carries the
precondition: everything the test calls must stay in memory. The
message for a sleep in a fake leaves it out, as it has simpler fixes to name.

Not reported, because each is already the idiomatic form, or the sleep is
the behaviour under test:

- a sleep in a `testing/synctest` bubble: in a function that uses synctest
  (`synctest.Test`, `synctest.Wait`), including the table funcs such a test
  runs in its bubble, and, in a file that imports synctest, in a helper or
  method rather than a `Test`, `Benchmark` or `Fuzz` function. In a bubble
  `time.Sleep` advances a fake clock: it is instant and deterministic;
- a sleep in a polling loop with a deadline: a `for` loop whose condition,
  post statement or body calls `time.Now`, `time.Since` or `time.Until`,
  receives from a `chan time.Time` (a timer, a ticker, `time.After`), or
  calls a context's `Done` or `Err`. That is a hand-written
  `require.Eventually`;
- a sleep in a bounded poll: a counted loop (`for i := 0; i < 100; i++`,
  `for range 1000`) that checks a condition and leaves (a `break`, a
  `return`, or a call in its condition, `i < 50 && !ready()`). The count is
  the deadline. A counted loop that never leaves early paces an action, and
  is still the core case;
- a retry loop in a function literal handed, with a `time.Duration`, to a
  function that runs it (`ExecuteWithTimeout(t, 10*time.Second, func() {
  ... })`): the loop has that deadline;
- the pace of a load loop: a `for` with no condition, in a goroutine, that
  calls the code and leaves only when that call fails or its context ends
  (`g.Go(func() error { for { put(); time.Sleep(d) } })`), and the pace of a
  slow reader, a loop over a scanner's `Scan` or a cursor's `Next`;
- a sleep for a time the server gave (`time.Duration(lease.TTL) *
  time.Second`, `lease` being what a call in the test returned);
- a sleep in a `Benchmark` function: the simulated work being measured;
- a sleep in a function that calls `os.Exit`: a re-exec'd child process
  modelling a slow program, which no clock in the test can fake;
- a sleep in a function that flushes (an `http.Flusher`'s `Flush`): pacing
  a stream, where the pace is the rate under test;
- a loop counting its tries in its body (`for attempt < 3 { ...; attempt++ }`)
  that leaves when the condition holds: a bounded poll like a counted
  `for`;
- a sleep in a fake whose duration is read from a struct field, a
  parameter, or a local or constant of the test around it, directly or through locals
  (`time.Sleep(m.commitDelay)`, `newServer(t, delay)`): the delay is already
  the setting the fix asks for;
- a sleep over a window the test measures: `time.Now()` is read in the
  statement before it and `time.Since` of that shortly after, so what is
  checked scales with the time that really passed;
- a sleep of a random duration: jitter on purpose, with no moment to wait
  for;
- a sleep the test's own bound is set from (`const delay = ...`, then a
  check that the call took at least `delay`): the delay is what is
  measured;
- a sleep for a part of a timeout the test itself gave the code
  (`h.idle = idleTimeout`, then `time.Sleep(idleTimeout / 2)`), where the
  test cannot use synctest: the delay is already that setting;
- a bare `for { time.Sleep(time.Hour) }`: a helper process parking its main
  goroutine with a timer pending, which waits for nothing;
- a sleep that ends a test run only when an environment variable asks for it
  (its body reads the variable, and an `if` returns or skips): a child
  process another test starts and kills, which the sleep keeps alive;
- a sleep in a function taking a `*testscript.TestScript`: it implements a
  script's `sleep` command, whose waiting is what the script asked for;
- outside a loop, a goroutine or a fake, a sleep in a test that runs only
  with credentials for a remote service (it calls a `Skip...` helper named
  for a token, credential, tenant or account, or skips when such an
  environment variable is unset): against a real remote API there is no
  clock to fake, and the sleep often separates the server's own
  timestamps.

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

A sleep that is the last statement of a test checks nothing. If it lets
something end before the test returns (a goroutine, a child process), wait
for that itself (the code's `Stop`, a channel, `wg.Wait`, `cmd.Wait`).
Otherwise delete it.

When the sleep waits for nothing, and is the scenario itself (slow work the
test simulates, a peer that holds its connection open), keep it, in a constant
whose name says so.

When the delay is the thing under test (a timeout, a TTL, a debounce), run
the test in a synctest bubble (Go 1.25), where the sleep costs nothing:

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

Everything a bubble's test calls must stay in memory. A goroutine blocked on
real I/O (a socket, a process, a file watch) is not durably blocked, so the
bubble's clock stops and the test hangs until `go test`'s timeout. Look past
the test: code that falls back to a real client when a field is nil dials out
from a test that opens no socket itself, and may do so only on the machine
where something answers. Fake every such dependency first:

```go
// Before: Metadata is nil, so Apply asks the real metadata service. That
// fails at once on a laptop; on a cloud CI runner it answers, its
// keep-alive connection waits on the network, and the bubble hangs.
synctest.Test(t, func(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- Section{}.Apply(ctx) }()
	synctest.Wait()
	cancel()
	...
})

// After: the fake the file's other tests use keeps it all in memory.
	go func() { errc <- Section{Metadata: fakeMetadata}.Apply(ctx) }()
```

When a goroutine only puts one call off, the delay decides whether the code
is already waiting when it comes. Make the call from a point the code
reaches while it waits, or let a context do it:

```go
// Before: on a slow machine the cancel comes before Wait has started.
go func() { time.Sleep(30 * time.Millisecond); cancel() }()
err := probe.Wait(ctx)

// After: the first try cancels, so Wait is surely waiting.
probe.Dial = func(string) error { cancel(); return errRefused }
err := probe.Wait(ctx)

// After: where there is no such point.
ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
defer cancel()
err := probe.Wait(ctx)
```

### `wait`

Wait on what the goroutine signals. Where the test waits for its end further
down, the sleep only gives it time to get under way: have it say so, and keep
the later wait.

```go
// Before: on a slow machine the publisher has not begun when we subscribe.
wg.Go(func() { h.publish(500) })
time.Sleep(time.Millisecond)
sub := h.subscribe()
wg.Wait()

// After: the subscribe surely lands among the events.
begun := make(chan struct{})
wg.Go(func() { h.publish(1); close(begun); h.publish(499) })
<-begun
sub := h.subscribe()
wg.Wait()
```

### `window`

The check after the sleep holds from the start, so there is nothing to
poll. Send a later event down the same path and wait for that one: the
earlier one has then been dealt with, however slow the machine. With no
later event to send (a barrier that must hold), wait until the code has got
as far as it can, by a hook or a count of its waiters or tries, then check.

```go
// Before: passes on a slow machine whatever the planner does.
task.NotifyDone(ignored)
time.Sleep(150 * time.Millisecond)
if n := calls.Load(); n != 0 {
	t.Fatalf("an ignored wake ran the planner %d times", n)
}

// After: once the second event is handled, the first one was too.
task.NotifyDone(ignored)
task.NotifyOOB(callback)
waitFor(t, sawOOB.Load)
if n := calls.Load(); n != 1 {
	t.Fatalf("planner ran %d times, want once, for the callback", n)
}
```

In memory, `synctest.Test` does it without a second event: after
`time.Sleep` or `synctest.Wait` in the bubble, every goroutine has run as
far as it can. When the count should instead come down to the value
checked, poll it with a deadline.

### `poll`

Give the loop a deadline and a failure that says what it waited for, or
use `require.Eventually`:

```go
// Before: hangs for ten minutes if the row never appears.
for !store.Has("issue-1") {
	time.Sleep(10 * time.Millisecond)
}

// After
deadline := time.Now().Add(5 * time.Second)
for !store.Has("issue-1") {
	if time.Now().After(deadline) {
		t.Fatal("issue-1 never stored")
	}
	time.Sleep(10 * time.Millisecond)
}

// After: or
require.Eventually(t, func() bool { return store.Has("issue-1") }, 5*time.Second, 10*time.Millisecond)
```

In a goroutine, bound the loop and report through a channel the test
waits on, since `t.Fatal` must run on the test's goroutine:

```go
// Before
go func() {
	for !stopper.called.Load() {
		time.Sleep(5 * time.Millisecond)
	}
	close(stopper.release)
}()

// After
errc := make(chan error, 1)
go func() {
	deadline := time.Now().Add(5 * time.Second)
	for !stopper.called.Load() {
		if time.Now().After(deadline) {
			errc <- errors.New("GracefulStop never called")
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(stopper.release)
	errc <- nil
}()
...
if err := <-errc; err != nil {
	t.Fatal(err)
}
```

### `wait`

Wait for the goroutine itself, not for a guess at how long it takes:

```go
// Before: hopes the request is under way after 100ms.
go func() { h.serve(req) }()
time.Sleep(100 * time.Millisecond)
cancel()

// After: the goroutine says when it got there.
started := make(chan struct{})
done := make(chan struct{})
go func() { defer close(done); h.serve(req, started) }()
<-started
cancel()
<-done
```

When the code under test gives no signal, run the test inside
`synctest.Test` and call `synctest.Wait()`, which returns once every
goroutine in the bubble is blocked. When it cannot run in a bubble (a real
database holds the lock the goroutine waits on), add a test seam: a hook
the code calls, or a channel it signals, at the point the test waits for.

```go
// Before: hopes the DELETE is queued behind the lock after 50ms.
go func() { delDone <- doDelete(h, id) }()
time.Sleep(50 * time.Millisecond)
tx.Rollback()

// After: the code signals when it starts waiting for the lock.
m.onLockWait = func() { close(waiting) }
go func() { delDone <- doDelete(h, id) }()
<-waiting
tx.Rollback()
```

### `timestamp`

Set the times the code compares instead of waiting for the clock to move:
give the value its timestamp, let the test control the clock (a `now` func
or clock field), or set a file's mtime with `os.Chtimes`. The test is then
exact on any clock resolution.

```go
// Before: hopes a millisecond separates the two timestamps.
Enqueue(dir, expired)
time.Sleep(time.Millisecond)
Enqueue(dir, QueuedNudge{Message: "fresh"})

// After
Enqueue(dir, expired)
Enqueue(dir, QueuedNudge{Message: "fresh", Timestamp: expired.Timestamp.Add(time.Second)})

// Before: sleeps past the filesystem's mtime resolution.
time.Sleep(20 * time.Millisecond)
touch(path)

// After
touch(path)
later := time.Now().Add(time.Hour)
os.Chtimes(path, later, later)

// Before: waits a second so a DATETIME column orders two rows.
older := writeSession(t, "a")
time.Sleep(1100 * time.Millisecond)
newer := writeSession(t, "b")

// After
older := writeSession(t, "a", base)
newer := writeSession(t, "b", base.Add(time.Second))
```

When the code stamps its own times and takes none, loop until the clock,
cut to the precision the code keeps, is past the last stamp, or set that
stamp back in the store it is kept in (`UPDATE leases SET started_at = ...`).

### `fake-latency`

When the delay is the scenario (a handler that must fail after a slow
start, an answer that comes within a grace period), make the delay a field
or a parameter that only the tests needing it set, as short as they can
bear, or run the test inside `synctest.Test` when it all stays in memory,
which an `httptest.Server` does not. Blocking on the
request's context would hang such a test, since nothing cancels it. When
the fake only has to hold until the caller gives up or the test lets it go,
block instead. A fake whose delay makes calls overlap (to show that a sweep
is concurrent, or that a limiter holds) counts them in and blocks each until
as many as the test expects are in, with a deadline so that a failure ends;
one that slows a consumer so that work queues up blocks its first call until
the test has sent all the queue can take. A delay that is the scenario and is
written in one test only, such as a reply that must come within a client's
budget, is named beside the timeout, one set from the other:

```go
// Before: will 120ms stay inside the budget on a loaded machine?
time.Sleep(120 * time.Millisecond)

// After
const budget = 400 * time.Millisecond
const reply = budget / 4
...
time.Sleep(reply)
```

A handler whose sleep names a timeout
(`time.Sleep(fetchTimeout + 500*time.Millisecond)`), or that sits in a
test named for a timeout or a deadline (`TestSendWebhookTimeout`), gets
its own message, as which fix is right depends on the client. When the
client is meant to give up, block on `r.Context().Done()`, which returns
once it hangs up. Read the body first: the server notices a hang-up only
after the body is read, so a handler of a POST that does not read it
blocks for good and `srv.Close` with it. When the client is meant to
outlast the sleep, keep the reply, and set the delay from the timeout as
above. `synctest` helps with neither, as it cannot advance time past a
goroutine blocked on a real socket.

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

A sleep that is the scenario, a TTL or a deadline to run out, runs inside
`synctest.Test` when only Go's clock judges it. When something else judges
it (a database's clock, a server), make the duration a setting the test
sets to milliseconds, or give the code a `now` the test moves. For a
context that has already expired, set a past deadline
(`context.WithDeadline(ctx, time.Now().Add(-time.Second))`) and drop the
sleep.

```go
// Before: waits out a real one-second deadline.
ctx, cancel := context.WithTimeout(ctx, time.Second)
defer cancel()
time.Sleep(700 * time.Millisecond)

// After: inside synctest.Test the same lines take no real time.
synctest.Test(t, func(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	time.Sleep(700 * time.Millisecond)
	...
})
```

## When an ignore is right

A finding is wrong only when the sleep is genuinely the best tool. "False
positive" alone is not a reason. The legitimate ones:

- the delay is under test and synctest cannot run it: real network I/O, a
  subprocess, or a server outside the bubble (a slow write that must still
  succeed against a real socket timeout);
- the test measures wall-clock behaviour on purpose, such as a test of a
  rate limiter outside a benchmark.

```go
//gosloplint:ignore testsleep the retry backoff against a real server is what this test measures; synctest cannot run it
time.Sleep(backoff)

//gosloplint:ignore testsleep:fake-latency the real socket's write timeout is under test; synctest cannot fake it
time.Sleep(3 * headerTimeout)
```

A backoff that only runs in-process is not such a case: move it into
`synctest.Test` instead.

Flags: none.
