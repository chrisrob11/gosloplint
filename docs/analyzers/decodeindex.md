# decodeindex

Reports reading a decoded value by position, `tup[i]`, when the guard on the
decode exits silently. A decoder such as a tuple `Unpack` returns a slice
whose layout the reader assumes; when the layout changes, every value fails
the guard, and a silent guard skips them all while the caller sees success.
A sibling of [emptyid](emptyid.md).

```go
// Bad: after a key layout change, every key is "corrupt" and skipped.
for _, k := range keys {
	tup, err := space.Unpack(k)
	if err != nil || len(tup) < 2 {
		continue
	}
	user := tup[0] // reported
	// ...
}

// Good: a key that does not decode is a bug, so say so.
for _, k := range keys {
	tup, err := space.Unpack(k)
	if err != nil || len(tup) < 2 {
		return fmt.Errorf("key %x: want (user, time): %w", k, err)
	}
	user := tup[0]
	// ...
}
```

Reported, in non-test, non-generated files: an index expression `x[i]` where
`x` is a slice or array assigned from a decoder call, when an `if` between the
decode and the read tests the decode's failure (its error `!= nil`, or
`len(x)` `==`, `!=`, `<` or `<=` a bound, alone or joined with `&&` or `||`),
does not contain the read, and exits silently: `continue`, `break`, a bare
`return`, or a return of nothing but zero values (`nil`, `0`, `""`, `false`,
`T{}`), with no call before it.

Not reported: a read with no guard, or with any loud guard (one that returns a
non-nil error, panics, or calls anything, such as a logger, before leaving); a
read inside the guarded branch (`if len(tup) > 1 { tup[1] }`); a guard on a
different error or slice, matched by object, never by name; slicing
(`tup[1:]`) and ranging.

Flags:

- `-decodeindex.decoders` (default `Unpack`): comma-separated decoders. A bare
  name matches any function or method of that name; a qualified one,
  `pkg/path.Func` or `pkg/path.Type.Method`, only that one.
  In golangci-lint it is the `decodeindex.decoders` setting.

## How to fix

Make the guard loud. A value that does not decode means the layout and the
reader disagree, which is a bug to surface, not a row to skip. Return an
error that names the key and the layout the reader expects, or log it if the
loop must go on.

```go
// Before: after a key layout change, every key is skipped and the caller
// sees an empty, successful result.
for _, k := range keys {
	tup, err := space.Unpack(k)
	if err != nil || len(tup) < 2 {
		continue
	}
	users = append(users, tup[0].(string))
}

// After
for _, k := range keys {
	tup, err := space.Unpack(k)
	if err != nil || len(tup) < 2 {
		return nil, fmt.Errorf("key %x: want (user, time): %w", k, err)
	}
	users = append(users, tup[0].(string))
}
```

When one bad value must not stop the rest (a scan over data written by
older versions), log it before `continue`, so a layout change shows up as a
burst of log lines rather than as missing data.

## When an ignore is right

"False positive" alone is not a reason: say why skipping a value that does
not decode is correct here. The few that hold:

- The range deliberately holds keys of several layouts, and the guard picks
  out the one this loop reads (say which layouts share the range).
- A caller you do not control fixes the result as a bool or a count with no
  way to carry an error, and a log is already written further up.
