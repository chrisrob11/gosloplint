# singletable

Reports a test that loops over a table of one case. A table earns its loop
from a second row; with one, the struct type, the literal and the loop are
scaffolding around a single call. Write the case directly.

Reported, in a `Test` function of a `_test.go` file, is a `for ... range` over
a slice composite literal with exactly one element, written in the range
clause or held in a local that nothing else uses:

```go
// Bad
cases := []struct{ in, want string }{{"a", "A"}}
for _, c := range cases {
	t.Run(c.in, func(t *testing.T) { assert.Equal(t, c.want, Upper(c.in)) })
}

// Good
assert.Equal(t, "A", Upper("a"))
```

Not reported: a table of two or more cases; a local that is appended to,
passed on, or used again, since it may hold more than one case when it is
ranged; an empty literal; a map or array literal; a loop in a helper that is
not a `Test` function; a one-case table in one branch of an `if` on
`runtime.GOOS` or `runtime.GOARCH` whose other branch ranges over a table
of the same type with more cases. The two are one table split by
platform, and the short one keeps its sibling's shape:

```go
// Not reported: unixData mirrors windowsData.
if runtime.GOOS == "windows" {
	for i, d := range windowsData { /* three cases */ }
} else {
	for i, d := range unixData { /* one case */ }
}
```

Flags: none.

## How to fix

Write the one case directly: drop the struct type, the literal and the
loop, and keep the call and its assertion. Add a table back when a second
case arrives.

```go
// Before
cases := []struct{ in, want string }{{"a", "A"}}
for _, c := range cases {
	t.Run(c.in, func(t *testing.T) { assert.Equal(t, c.want, Upper(c.in)) })
}

// After
assert.Equal(t, "A", Upper("a"))
```

If the subtest's name matters for running it alone, keep one `t.Run` with a
literal name around the call.

## When an ignore is right

"False positive" alone is not a reason, and "more cases will come" is not
one either: add the table when they do. A table that is appended to,
passed on or used again is already not reported, so there is rarely a case
left; write the test directly.
