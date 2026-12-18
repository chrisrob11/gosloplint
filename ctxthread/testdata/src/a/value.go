package a

import (
	"context"
	"net/http"
)

type userKey struct{}

// User is who sent a request.
type User struct{ Name string }

// NewContext and FromContext are the setter and accessor the context
// package documents, on an unexported key type: not reported.
func NewContext(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// FromContext returns the user stored in ctx.
func FromContext(ctx context.Context) (*User, bool) {
	u, ok := ctx.Value(userKey{}).(*User)
	return u, ok
}

// A setter and an accessor on a request, as middleware writes them: not
// reported.
func withUser(r *http.Request, u *User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userKey{}, u))
}

func isAdmin(r *http.Request) bool {
	u, _ := r.Context().Value(userKey{}).(*User)
	return u != nil && u.Name == "admin"
}

// A read in business code spreads the key and its type assertion.
func audit(ctx context.Context, log func(string)) {
	if u, ok := ctx.Value(userKey{}).(*User); ok { // want `value-outside-accessor: ctx.Value\(userKey\{\}\) outside an accessor spreads the key and its type assertion: add a small func beside the key's declaration`
		log(u.Name)
	}
}

// Middleware setting the value inline instead of through the setter.
func authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := &User{Name: r.Header.Get("X-User")}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u))) // want `withvalue-outside-setter: context.WithValue outside a setter spreads the key and its value's type`
	})
}

// A key of a built-in type collides with any other package's. It is
// reported once, at its declaration, not at each use.
const tenantKey = "tenant" // want `basic-key: tenantKey is a context key of type string, which collides with any other package's key of that type and value \(SA1029\): declare an unexported key type \(type ctxKey struct\{\}\) and use it; if other packages must set the value, export a setter`

func withTenant(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, tenantKey, id)
}

func tenantOf(ctx context.Context) string {
	id, _ := ctx.Value(tenantKey).(string)
	return id
}

func tenant(ctx context.Context) string {
	id, _ := ctx.Value("tenant").(string) // want `basic-key: ctx.Value\("tenant"\) uses a key of type string`
	return id
}

// TraceKey is exported, so any package can bypass the setter and accessor.
type TraceKey struct{}

// WithTrace stores a trace id.
func WithTrace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, TraceKey{}, id) // want `exported-key: context.WithValue\(\.\.\., TraceKey\{\}, \.\.\.\) is written through a setter, but the key type TraceKey is exported`
}

// TraceFrom returns the trace id.
func TraceFrom(ctx context.Context) string {
	id, _ := ctx.Value(TraceKey{}).(string) // want `exported-key: ctx.Value\(TraceKey\{\}\) is read through an accessor`
	return id
}

// Another package's key in an accessor is the best this package can do:
// not reported.
func serverOf(r *http.Request) *http.Server {
	s, _ := r.Context().Value(http.ServerContextKey).(*http.Server)
	return s
}

// Outside one, the accessor belongs in this package.
func logServer(r *http.Request, log func(string)) {
	if s, ok := r.Context().Value(http.ServerContextKey).(*http.Server); ok { // want `value-outside-accessor: r.Context\(\).Value\(http.ServerContextKey\) outside an accessor .* add a small func in this package`
		log(s.Addr)
	}
}

// A key typed any is forwarded from the caller, as a context wrapper's
// WithValue does: its caller's key decides. Not reported.
func with(ctx context.Context, key, val any) context.Context {
	return context.WithValue(ctx, key, val)
}

var _, _, _, _ = withUser, isAdmin, audit, authenticate
var _, _, _, _ = withTenant, tenant, serverOf, logServer
var _ = with
