# dupl

Reports copied code within a package: two runs of statements with the same
syntax tree shape, names and literal values aside, long enough that one
function both call was the better choice. Generated code copies whole
blocks where a person would have extracted a helper, and each copy then
drifts on its own.

```go
// Bad: Monthly is Weekly with the names changed.
func (t Totals) Weekly(days []int) int {
	sum, peak := 0, 0
	for _, d := range days {
		// ...
	}
	return sum / peak
}

func (t Totals) Monthly(weeks []int) int {
	total, top := 0, 0
	for _, w := range weeks {
		// ...
	}
	return total / top
}

// Good: one function, called twice.
func (t Totals) Weekly(days []int) int   { return t.clampedMean(days) }
func (t Totals) Monthly(weeks []int) int { return t.clampedMean(weeks) }
```

Checks, each with its own fix:

| check | reports | fix |
|---|---|---|
| `dupl` | a copy within a package's code | one function both copies call |
| `dupl:test` | a copy between two `_test.go` files of a package, with `tests` set | one table-driven test, or a helper that calls `t.Helper()` |
| `dupl:cross` | a copy across packages, reported by [`gosloplint dupl`](../dupl-command.md) alone | one function in a package both import |

A clone is reported once per pair of functions, at the later occurrence (by
file name, then line), naming the lines of the earlier one: `lines 31-49
duplicate lines 8-26 of totals.go (Totals.Weekly)`. Each copy is reported
once, against the earliest copy before it, so a run copied into twelve
functions makes eleven findings, not one for every two of them. Each side's lines cover
every run the pair shares in step: in the same two statement blocks, as
far into each. A run of another block pairing with the same earlier copy
(the third of three closures in one list, all copies of the first) is not
in step, so it does not widen the first finding; the two sides stay the
size of the copy. And the two sides never overlap: within one function, a
run that would widen one side into the other is left out.

How code is compared: each statement is reduced to the sequence of its
syntax node kinds, keeping every operator, assignment and branch token, and
the kind of every literal, but no identifier name or literal value. So
`a := x + 1` and `total := y + 2` match, while `a := x - 1`, `a = x + 1` and
`a := x + "1"` do not. A run is consecutive statements of one block (a
function body, a nested block, a closure, a `case` body) whose nodes reach
the minimum; two runs match when their statement shapes are equal in order.

Two runs that match are then read with their types, so the package must
compile. A difference is a value, a constant, a type, a function or a package
name that is not one thing in both: a local under another name is not one,
nor is a type under another name (`os.DirEntry` and `fs.DirEntry`), while two
packages' own `ErrUsed`, or the method `Close` of two types, are, though
spelled alike.

Not reported: a composite literal, compared as one node whatever it holds,
since two tables of one shape are data, not a decision made twice; a
switch's or select's list of clauses, a dispatch table (each clause body is
still compared on its own); a run of flag registrations, routes or setters
that only shares its shape: a run whose every statement is a bare call, its
arguments each a name, a literal, a field or its address, a composite or
function literal, or a string joined from those and a string literal (help
text ending in a shared constant), or such a call guarded by `if err :=
f(x); err != nil { return err }`, is a copy only when it is also spelled
alike, the same literal values and called names (and, with no literal in a
statement, the same names), since any two such runs of one length match on
node kinds; two lists of one function: runs of three or more statements
all of one shape, such as the two halves of one list of counters added
(`d.Hits += o.Hits`, ...), of fields decoded one `if` at a time, or the
field lists of two `case` bodies, are entries of data, not a copy (a list
in one function is still compared with a list in another); a statement
repeated in place, two overlapping runs of one block; a thin typed wrapper
of a shared helper, a run whose one call passes function literals to a
function (generic or not), with nothing else around it but log calls and a
return of plain values, and which reaches the minimum only with the
literals' bodies (`deps := collect(list, func(d *data) []string {...},
parsePip, keyOf)` in `collectPip` and again in `collectNpm`): the helper is
already shared, and each literal's body is still compared on its own, so a
literal copied into two wrappers is reported there; one short step written once per type, ten lines or fewer
in functions whose signatures name different types, where every way the
copies differ (a call, a field, a type, a message) spells that difference
of the types: an RPC service's `ListActors` and `ListActorTemplates`
handlers, each validating with `ValidateListActorsRequest` or
`ValidateListActorTemplatesRequest`, calling `ListActors` or
`ListActorTemplates` and wrapping "listing actors" or "listing actor
templates", which a generic helper could share only with a parameter per
difference; a function whose doc comment says, in one sentence, that it is a
copy and why it stays one ("a duplicate of validation's canonicalActor, kept
rather than sharing an import"), or that the compiler must inline it, which a
call inside may stop; a fork of the standard library, a package half or more of whose
files carry the Go Authors' copyright (a file or two borrowed does not
make one), whose own files sit beside upstream's
code on purpose, so the fork can follow it (but not the standard library
itself, or `golang.org/x`); generated files, by their `// Code generated
... DO NOT EDIT.` header, a name ending in `.autogen.go`, or a note above
the package clause saying "DO NOT EDIT" or that the file is autogenerated
(swag's `GENERATED BY SWAG; DO NOT EDIT`); `_test.go` files unless `tests`
is set, since test tables and setup repeat by design.

A pair is reported only where one function would read better than the two
copies, and its range is cut to the part that one function can take. The
range is narrowed, and the pair dropped when no part of the minimum size is
left, where:

- a statement of one copy has no match in the other: two functions that
  start and end alike are not copies in between;
- one copy ranges over or indexes a slice where the other does a map: no one
  function does both;
- the copies call two functions or more that differ (`loadUser` and
  `saveUser`, `loadTeam` and `saveTeam`): two steps in common order are not
  one decision. A method of the two receivers' types, each type declaring
  its own, counts as a call that differs, and so does a function each package
  declares for itself, unless the two are word for word the same;
- the range is left in two ways: a `return` and a `continue`, a `continue`
  and a `break`, or a `goto`. One bool cannot tell a caller which;
- the function would need a type parameter and the range is 15 lines or
  fewer, or it would need two funcs or more to read fields of values of two
  types, which no type parameter can: an int and a float histogram's
  builders, the rollout diffs of a StatefulSet and a DaemonSet;
- the function would be handed, and hand back, a value for every 20 nodes or
  fewer, three values for a run of the minimum size: its parameters and its
  calls would be as long as what they replace. Each place the copies differ
  in is a value, and each variable later code reads. A field that no one
  argument can stand for counts twice, as it takes a func: one read from two
  elements (`out[i].Name < out[j].Name`), from a variable of the range
  itself, or set in a value the range allocates;
- with what its early returns need back, the function would be handed and
  hand back five values or more, with fewer than 60 nodes for each.

A run whose only shareable part, on one side of a `defer`, is under two
thirds of the minimum size is left alone too, unless the whole run is twice
the minimum or more: then one function can take the rest of each caller as a
func and call it last, with everything still held. That one is left alone
too when a deferred cleanup reads a variable the rest goes on setting (a
slice of opened queriers it appends to), which the func's copy would hide.

A copy that differs in one call alone, the same steps calling
`normalizeStoredModelNames` in one handler and `normalizeStoredModelProviders`
in the other, says so in its finding: a near-copy that differs in one call
is where a mismatch hides, so check each copy calls the one it needs before
sharing the statements.

A message names the fix that a literal move of the lines would not get
wrong. Read every part of it:

| message says | why |
|---|---|
| `move lines 54-63 ..., and leave` a `defer` `in each copy` | the run holds a `defer` with statements after it that need what it releases; in a shared function the unlock or close would run when that function returns, before them |
| `takes what follows them in each copy as a func` | the same, when no side of the `defer` is worth a function of its own but the whole is: `withLock(ctx, func(db *DB) error { ... })` |
| `the return at line 59 must still end each caller` | a `return` ends only the shared function once moved. One whose error is shown not to be nil there (`fmt.Errorf(...)`, a sentinel, `err` under `if err != nil`) is left out, as the caller checks it; `return c.replyError(...)`, nil once the reply is sent, is not |
| `the continue at line 97 must stay in each caller` | a function cannot leave its caller's loop |
| `return x and y, which later statements of the caller read` | variables the run sets and later code uses |
| `pass failed in and return it, as these lines read its old value, or keep it on some path` | the variable is set before the range, and not on every path through it: a function that only returned its own would clear what an earlier pass found |
| `the error returned at line 87 ends each caller, and err does not: return the two as two results` | one copy's error ends its caller and the other is passed on: in one result, the caller could not tell which it got |
| `declare scope in each caller, whose later statements set it` | the range declares a variable that only later code fills, and the declaration moves away with the range |
| `return a pointer to b` | its type must not be copied once used: a `strings.Builder` or `bytes.Buffer`, a lock or an atomic, or a struct holding one |
| `pass a pointer to b, which these lines change in place` | the run sets a field of `b`, or calls a method with a pointer receiver on it (`annos.Add(err)` on a nil map), and the caller reads `b` after: a copy would keep the change to itself |
| `by pointer if the function literal here that uses it can still run after these lines` | the literal keeps setting its own variable, and a copy returned to the caller never hears of it |
| `call recover in each deferred function` | `recover` returns nil unless the deferred function itself calls it |
| `the copies differ at line 57 (... here, ... there)` | merging them as they stand would give one caller the other's value; each difference is a parameter, or a drift to settle first; a call is a func parameter, and a type a type parameter. Strings that differ by one word, the same each time, are one parameter: the first is shown and the rest counted |
| `each copy builds its own x509.Certificate{...}, to pass whole` | two long literals differ in several places: the function takes the value |
| `each copy has its own ErrUsed` | each package, or type, declares its own under one name, or one copy takes from its caller what the other has from its package: pass it |
| `move check with them, which both packages declare alike` | the two packages hold a copy of this function too, so it moves with its callers |
| `pass the values of req.ID, as no type parameter can read a field` | the range reads a field of values of two types; the function takes the field's value, not the struct |
| `take a pointer to it.histogramIterator, of a type both copies hold` | the two types embed one struct, or one embeds the other, and the fields used are that struct's |
| `take d.cfg.Region, ... as one struct that each caller fills` | the same, for three fields or more |
| `no type parameter can read req.ID, so pass a func that returns it` | the same, where the function holds the value itself: pass a getter, or share only the lines after the read |
| `pass pointers to s.mu and s.cache, ...: s.mu must not be copied` | the range locks a field of values of two types: a copied lock guards nothing, and what it guards must be read while it is held, not by the caller beforehand |
| `set cfg.Region in each caller, from a value the function returns` | the range sets a field of values of two types, which the function cannot |
| `move x.buf and x.status into a struct that both types embed` | the same, for fields of two types the package declares: the shared lines become a method of the embedded struct, so what else reads the field meanwhile still sees it |
| `a field of a value these lines make, ... as a func` | the field belongs to a variable of the range, or to a value it allocates, so no caller has its address: pass a func that reads or sets it |
| `test x for nil in each caller and pass the answer` | the two are pointers of two types, and a nil pointer passed as an interface is not nil; reading a field of a nil one to pass it panics |
| `take resp as a pointer to the type parameter (*T)` | the range makes `resp`, or hands it on whole, and tests it for nil: `resp == nil` compiles for a `*T`, not for a `T` |

Why three: a run is the shortest that reaches the minimum size, so three
or more statements of one shape are each under half of it, one or a few
lines each, the entries of a list. One or two statements of one shape that
reach it are blocks of eight lines or more, and two such blocks side by
side are a copy a helper should take:

```go
// Reported: each block parses one index; a parseIndex helper is the fix.
if start != "" {
	startIndex, err = strconv.Atoi(start)
	if err != nil {
		log.Warn("variadic placeholder " + tok.Text + " has an invalid start index", ...)
		return false, 0, 0
	}
}
if end != "" {
	endIndex, err = strconv.Atoi(end)
	if err != nil {
		log.Warn("variadic placeholder " + tok.Text + " has an invalid end index", ...)
		return false, 0, 0
	}
}
```

A finding is suppressed with
[`//gosloplint:ignore dupl <reason>`](../ignore.md)
at the later copy. The alias `dupl-ok` leaves a function out of the comparison
entirely, from a line in its doc comment, and the reason is required:

```go
//gosloplint:dupl-ok the two drivers must stay independent for the benchmark
func (d *Driver) replay() { /* ... */ }
```

A reason that would fit any copy ("intentional", "ok", "by design") exempts
nothing, as a missing one does, so the copy is reported.

## How to fix

Move the shared statements into one function and call it from both
places, passing what differs as parameters. Two copies that differ only
in a value become one function of that value; two that differ in a step
take the step as a func parameter, a generic helper with typed wrappers
when the copies differ in a type, or stay apart if that reads worse.
When the finding says the copies differ in one call, first decide which
call each needs: if one is a mistake, fix it, and the copies may then
differ in nothing.

```go
// Before: one handler normalizes providers, the other names, after the
// same lock, load and bounds check.
cfg, err := config.LoadConfig(h.configPath)
// ...
normalizeStoredModelNames(cfg)

// After: both load through one function; which normalization runs is
// decided once.
cfg, ok := h.loadModelAt(w, idx)
if !ok {
	return
}
```

```go
// Before: the second block is the first with "start" renamed "end".
if start != "" { /* parse, log, return */ }
if end != "" { /* parse, log, return */ }

// After
startIndex, ok := parseIndex(tok, start, "start", 0)
if !ok {
	return false, 0, 0
}
endIndex, ok := parseIndex(tok, end, "end", argCount)
if !ok {
	return false, 0, 0
}
```

A run with a `defer` in it: the lock must outlast the write after the run,
so the `defer` stays where it is and the rest is shared.

```go
// Before: setPending is setRun with the field changed.
func (m *manifest) setRun(class string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.frozen {
		return errFrozen
	}
	// ... more checks of m.run
	m.run = &failure{class}
	return nil
}

// After. Moving the two mu lines into checkFailure would unlock before
// m.run is written.
func (m *manifest) setRun(class string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if done, err := m.checkFailure(m.run, class); done || err != nil {
		return err
	}
	m.run = &failure{class}
	return nil
}
```

### `test`

Two tests that differ in an input and its expected result are one test
with two cases: make it table-driven, a case per value that differs, and
run each case in `t.Run`. When the copies are setup steps rather than
cases, move them into a helper that takes `t` and calls `t.Helper()`, so a
failure is reported at the test's line, and register what they `defer` with
`t.Cleanup`: a defer would run when the helper returns, not when the test does.

```go
// Before: TestParseLong is TestParseShort with "ab" and 2 changed.
func TestParseShort(t *testing.T) {
	got, err := parse("ab")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != 2 {
		t.Errorf("parse = %d, want 2", got)
	}
}

// After
func TestParse(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
	}{{"ab", 2}, {"abcdef", 6}} {
		t.Run(tc.in, func(t *testing.T) {
			got, err := parse(tc.in)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got != tc.want {
				t.Errorf("parse = %d, want %d", got, tc.want)
			}
		})
	}
}
```

A copy across packages, `dupl:cross`, moves into one function of a package
both import: see [`gosloplint dupl`](../dupl-command.md#how-to-fix).

## When an ignore is right

"False positive" alone is not a reason: two copies drift apart the first
time one is fixed and the other is not. An ignore (or `dupl-ok` on the
function) is right when:

- the copies must stay independent, such as two drivers kept apart for a
  benchmark, or a frozen copy of an old version kept to test migration
  from it;
- the code is generated but carries no generated header or note and its
  name cannot be changed (better: add the `// Code generated ... DO NOT
  EDIT.` line the Go tools look for).

Scope: one package pass, so a copy between two packages is not seen; run
[`gosloplint dupl`](../dupl-command.md) for those,
whose check and baseline key is `dupl:cross`. A copy within a package keeps
the key `dupl`, and one between two test files is `dupl:test`.

Flags:

- `-dupl.min-nodes` (default 0, meaning 60): the size a run must reach, in
  syntax nodes, about fifteen lines of ordinary Go. Below 60, route tables
  and repeated setup calls start to match.
- `-dupl.min-statements` (default 0, meaning 1): the length a run must reach,
  in statements.
- `-dupl.tests` (default false): read `_test.go` files too.
- `-dupl.exempt` (default empty): comma-separated patterns of what is not
  read: a package's import path, `...` matching any string, which covers its
  external test package too; or a file's base name, as a `path.Match` glob.

In golangci-lint they are `dupl.min-nodes`, `dupl.min-statements`,
`dupl.tests` and `dupl.exempt`, a list.
