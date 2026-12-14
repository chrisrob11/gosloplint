# errtemplate

Checks the fields passed to a templated error constructor against the
template they fill. Opt-in: with no `-errtemplate.ctor` it reports nothing.

```go
var codes = errcode.Table[Code]{
	TooLarge: {Name: "too_large", Message: "{size} > {limit} bytes"},
}

// Reported: no field "limit", and "sise" is no placeholder.
return codes.New(TooLarge, slog.Int("sise", n))
```

The compiler cannot see a missing or misspelt key, and the error renders with
a hole, on an error path nobody tests.

Reported, for each call of the constructor method on a package-level variable
of the same package initialised with a map composite literal, when the code
argument is a constant with an entry in that literal and every variadic
argument is a field the analyzer can read:

- a placeholder of the entry's template with no field of its key;
- a field whose key is no placeholder of the template;
- a key given twice.

A template is the entry's value when it is a constant string, or the constant
string of its `-field` field in a keyed struct literal (`""` when the literal
omits it). A field is a call of an attribute constructor whose key argument is
a constant string, or of a same-package function whose body is only
`return` of one.

Not reported, because nothing can be known for sure: a code that is not a
constant or has no entry, a template that is not constant, a table declared in
another package or not as a map literal, fields spread from a slice
(`attrs...`), and a field the analyzer cannot read. One unreadable field skips
the whole call, since it may carry the missing key.

Flags (each `-errtemplate.<flag>`, and in golangci-lint the
`errtemplate.<flag>` setting):

- `ctor` (default empty, meaning off): the constructor method,
  `pkg/path.Type.Method`, e.g. `example.com/app/errcode.Table.New`.
- `code-arg` (default 0): the index of the code argument.
- `field` (default `Message`): the struct field holding an entry's template.
- `placeholder` (default `{name}` or `{name:verb}`): a regular expression
  matching a placeholder, its first group the key.
- `optional` (default empty): two characters bracketing a segment whose
  placeholders may be left out, such as `[]` for `"{op}[ {key}]"`.
- `reserved` (default empty): placeholder keys the constructor fills itself,
  such as `op,err`, which are never passed as fields.
- `attrs` (default `log/slog`'s `String`, `Int`, `Int64`, `Uint64`,
  `Float64`, `Bool`, `Duration`, `Time`, `Any`): the field constructors,
  `pkg/path.Func`, whose first argument is the key.
