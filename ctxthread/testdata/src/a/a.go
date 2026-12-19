package a

import c "context" // an aliased import is still package context

var bg = c.Background() // want `background-global: context.Background in a package-level variable makes a context at import`

// Not reported: unexported types never given a context made from nothing
// hold a caller's, per call or per request.
type s struct{ ctx c.Context }

type embeds struct {
	c.Context
}

type two struct {
	a, b c.Context
}

// Not reported: a type embedding a Context is a context type of its own,
// deriving from the one it wraps, as caddy.Context is.
type Session struct {
	c.Context
}

func newSession() Session {
	return Session{Context: c.TODO()} // want `background: context.TODO creates a context from nothing`
}

// Reported: an exported type filled with a context made from nothing, in
// a literal or an assignment. Pair has two, one of them made at import.
type Pair struct {
	A, B c.Context // want `struct-field: Pair keeps context.Background in its field A, so its methods run under a context no caller can cancel or bound: take ctx as the first parameter of each method that needs it and delete the field` `struct-field: Pair keeps bg, a context made at import, in its field B`
}

func (p *Pair) reset() {
	p.A = c.WithoutCancel(c.Background()) // want `background: context.Background creates a context from nothing`
	p.B = bg                              // want `background-global: bg holds a context made at import`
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
	_ = c.WithValue(ctx, key{}, 2)       // want `withvalue-outside-setter: context.WithValue outside a setter`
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
var _, _ = newSession, (*Pair).reset
var _ = use
var _ = g
var _ = shadow
