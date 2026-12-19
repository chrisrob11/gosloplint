# selfassert

Reports, in `_test.go` files, an assertion that compares a value to itself and
so cannot fail. It usually arrives through a rewrite: both sides of a
comparison get changed to the same spelling, and the test stays green while
the property it protected is gone. Or it is a placeholder an agent wrote to
make a test look like it checks something.

Reported:

- a testify equality assertion (`Equal`, `EqualValues`, `Same`, `Exactly` and
  their `f` forms, in `assert` and `require`, as package functions or
  `*Assertions` methods) whose two compared arguments are the same
  expression;
- `x == x` or `x != x` (floating-point operands are skipped: `x != x` is the
  NaN test);
- two locals given the same initialiser, each assigned once, then compared,
  directly or inside larger expressions that differ only in which of the two
  they name, when nothing between could change either: the two definitions
  share a block, and every statement between them and the comparison (and
  before it in any block nested between) has no call but to a builtin or a
  conversion, no receive, no address taken, no assignment to either or to a
  variable the initialiser reads, and is not a compound statement. A call
  between makes the pair a before/after snapshot, which is a real assertion;
  so is a pair defined in different blocks, as one taken outside a subtest
  and one inside it.

Not reported: a side or an initialiser that can give a different value each
time it is evaluated, because then the comparison is a real check:

- a call to a function or method of this module, or through a func value:
  `f(x) != f(x)` is how a test says `f` is deterministic, `Shared() !=
  Shared()` how it says `Shared` returns a singleton, and `first := New();
  second := New(); if first == second` how it says `New` never hands out the
  same value twice;
- a channel receive: `<-ch` twice is two values;
- `make` and `new`: two fresh containers are usually filled by different
  routes before they are compared.

A call into the standard library or another module is still the same
expression twice (`info.Mode() != info.Mode()`, `strings.ToLower(s) ==
strings.ToLower(s)`): such a comparison checks none of this module's code.
"The same expression" is decided on the printed syntax tree, so formatting
does not matter; the aliased-initialiser check follows resolved variables, so
a shadowed name is a different variable. The not-equal assertions are never
reported: `assert.NotEqual(t, newID(), newID())` is how a test says a
function does not return the same thing twice.

## How to fix

Compare against the expected value, written out independently of the code
under test. The comparison as written passes whatever the code computes.

```go
// Before: one expression on both sides.
assert.Equal(t, got.Name, got.Name)

// After: the value the test expects.
assert.Equal(t, "db/users", got.Name)

// Before: a placeholder that is never false.
if kw != kw {
	t.Errorf("keyword %q is not lowercase", kw)
}

// After: the property the message names.
if kw != strings.ToLower(kw) {
	t.Errorf("keyword %q is not lowercase", kw)
}

// Before: two names for one value.
want := cfg.Fields
got := cfg.Fields
assert.Equal(t, want["cq"], got["cq"])

// After: the expected value, and the result of the code under test.
got := familyOf("root", cfg)
assert.Equal(t, "root/db/users", got["cq"])
```

Two constants compared read nothing of the code under test, so there is no
expected value to write: the test holds a copy of a check with a value
filled in. Call the code that makes the check, or delete the comparison.

```go
// Before: a copy of setDataDir's guard, with "" for its value.
if "" != "" && cfg.IsServerMode() {
	t.Error("clearing data-dir should not be blocked")
}

// After
if err := setDataDir(cfg, ""); err != nil {
	t.Errorf("clearing data-dir: %v", err)
}
```

When the check you meant is determinism or uniqueness, call the code under
test on both sides; that is not reported.

## When an ignore is right

Hardly ever: a comparison of a value to itself has no outcome to assert.
"False positive" alone is not a reason. The one legitimate case is a test of
the comparison itself, such as an `==` over a type whose comparability is
what the test pins down, and even then prefer comparing two independently
built values.

```go
//gosloplint:ignore selfassert pins that Key stays comparable: this line fails to compile if a field becomes a slice
_ = k == k
```

Flags: none.
