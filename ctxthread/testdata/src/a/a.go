package a

import c "context" // an aliased import is still package context

var bg = c.Background() // want `background-global: context.Background in a package-level variable makes a context at import`

type s struct{ ctx c.Context } // want `struct-field: context.Context stored in a struct`

type embeds struct {
	c.Context // want `struct-field: context.Context stored in a struct`
}

type two struct {
	a, b c.Context // want `struct-field: context.Context stored in a struct` `struct-field: context.Context stored in a struct`
}

type v struct{}

func (v) Value() int { return 0 }

type key struct{}

func use() {
	_ = bg // want `background-global: bg holds a context made at import`
	_ = bg // want `background-global: bg holds a context made at import`
}

func g(ctx c.Context, x v) {
	_ = ctx.Value(key{})                 // want `value-outside-accessor: ctx.Value\(key\{\}\) outside an accessor`
	_ = c.WithValue(ctx, key{}, 1)       // want `withvalue-outside-setter: context.WithValue outside a setter`
	_ = c.TODO()                         // want `background-in-scope: context.TODO ignores ctx`
	_ = x.Value()                        // a Value method that is not a context's
	_ = embeds{ctx}.Value(key{})         // want `value-outside-accessor: embeds\{…\}.Value\(key\{\}\) outside an accessor`
	h := func(ctx v) { _ = ctx.Value() } // a parameter named ctx that is not a context
	_ = h
}

// context.Background() in a comment is not a call.

func shadow() {
	bg := 1 // a local named bg is a different variable
	_ = bg
}

// Threading the caller's context is the shape that is never reported.
func threaded(ctx c.Context) error {
	ctx, cancel := c.WithCancel(ctx)
	defer cancel()
	return ctx.Err()
}

var _ = s{}
var _ = two{}
var _ = use
var _ = g
var _ = shadow
