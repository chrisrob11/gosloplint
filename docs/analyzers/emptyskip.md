# emptyskip

Reports a test whose whole body is `t.Skip`, `t.Skipf` or `t.SkipNow`, and an
unconditional subtest whose body is only a skip. Such a test occupies the
name, appears in the count and reads as coverage, while running nothing.

```go
// Bad: green, and tests nothing.
func TestUploadResumes(t *testing.T) {
	t.Skip("needs a live server")
}

// Good: a gated test with a body, or pending work behind the skip.
func TestUploadResumes(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a live server")
	}
	db := openDB(t)
	// ...
}
```

Not reported: a skip under a condition, a skip with statements after it
(pending work that runs the day the skip is removed), and a subtest created
inside an `if` or `switch` (a documented per-case N/A). A behaviour that
genuinely cannot be tested is exempted with a comment on the line above the
skip, and the reason is required:

```go
//emptyskip:ok this grammar shape cannot be built from source text
t.Skip("unreachable")
```

A skip whose message says the test is pending, and why, is not reported
either: the message is the record, and a marker above it would repeat it.
"pending" alone, or with a reason that would fit any test ("pending:
todo"), is none.

```go
t.Skip("pending: finalization lives in the JS action, not this package; " +
	"replace the skip with assertions once it lands")
```

Flags: none.

## How to fix

Write the test, or delete it. A skipped test with no body is a promise in
the test count that nothing keeps; track the missing test in an issue
instead.

```go
// Before: green in every run, testing nothing.
func TestUploadResumes(t *testing.T) {
	t.Skip("needs a live server")
}

// After: a fake stands in for the server, so the test runs everywhere.
func TestUploadResumes(t *testing.T) {
	srv := httptest.NewServer(resumableUpload(t))
	defer srv.Close()
	// ... upload, cut the connection, resume, check the bytes
}
```

When the test needs something only some environments have, keep the body
and gate it: `if testing.Short() { t.Skip(...) }`, or a skip when an
environment variable is unset, ahead of the real test. A skip with the test
behind it is not reported.

## When an ignore is right

"False positive" alone is not a reason. The one case that holds is a
behaviour that genuinely cannot be tested, such as a branch the input
grammar cannot reach, kept as a named placeholder. Say why on the line above
the skip, with the analyzer's own marker:

```go
//emptyskip:ok this grammar shape cannot be built from source text
t.Skip("unreachable")
```

A marker with no reason, or with one that would fit any test ("todo",
"intentional", "by design"), exempts nothing and is reported.
