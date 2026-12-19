package a

import (
	"context"
	"net/http"

	"a/ctxkeys"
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
	log("audit")
	if u, ok := ctx.Value(userKey{}).(*User); ok { // want `value-outside-accessor: ctx.Value\(userKey\{\}\) outside an accessor spreads the key and its type assertion: call FromContext, the accessor this package already has for it`
		log(u.Name)
	}
}

type reporterKey struct{}

// Not reported: the whole body reads the key and calls what it holds, so
// the function is the accessor.
func reportResult(ctx context.Context, tool string, err error) {
	if report, ok := ctx.Value(reporterKey{}).(func(string, error)); ok {
		report(tool, err)
	}
}

type proxyKey struct{}

// Not reported: the read sits in a small function literal bound to a
// name, the accessor the code around it calls.
func proxyFor(r *http.Request) string {
	fromCtx := func(ctx context.Context) string {
		u, _ := ctx.Value(proxyKey{}).(string)
		return u
	}
	return fromCtx(r.Context())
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
// It is reported once, at its declaration, not at each accessor and setter.
type TraceKey struct{} // want `exported-key: TraceKey is an exported context key type, so any package can read or overwrite its value: make WithTrace and TraceFrom, which already set and read it, the only way in, and move any use of the key in another package to them \(export them if one needs them\)\. Other modules can import this package, so mark the type Deprecated:, pointing at the two, and unexport it only when you know no code outside this module uses it`

// WithTrace stores a trace id.
func WithTrace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, TraceKey{}, id)
}

// TraceFrom returns the trace id.
func TraceFrom(ctx context.Context) string {
	id, _ := ctx.Value(TraceKey{}).(string)
	return id
}

// Another package's key in an accessor is the best this package can do:
// not reported.
func serverOf(r *http.Request) *http.Server {
	s, _ := r.Context().Value(http.ServerContextKey).(*http.Server)
	return s
}

// Outside one, the accessor for another module's key belongs in this
// package.
func logServer(r *http.Request, log func(string)) {
	log("serving")
	if s, ok := r.Context().Value(http.ServerContextKey).(*http.Server); ok { // want `value-outside-accessor: r.Context\(\).Value\(http.ServerContextKey\) outside an accessor .* call serverOf, the accessor this package already has for it`
		log(s.Addr)
	}
}

// A key another package of this module declares, read across packages:
// the accessor belongs beside it, for all of them to share.
func replacer(ctx context.Context, log func(string)) {
	log("replacing")
	if s, ok := ctx.Value(ctxkeys.ReplacerKey).(string); ok { // want `value-outside-accessor: ctx.Value\(ctxkeys.ReplacerKey\) outside an accessor .* add a small func beside the key's declaration, in package ctxkeys, so every package that reads it calls one`
		log(s)
	}
}

// Not reported: another module's key set as its owner documents, as an
// SDK's auth key is.
func signed(ctx context.Context) context.Context {
	return transport(context.WithValue(ctx, http.LocalAddrContextKey, "creds"))
}

func transport(ctx context.Context) context.Context { return ctx }

// A key typed any is forwarded from the caller, as a context wrapper's
// WithValue does: its caller's key decides. Not reported.
func with(ctx context.Context, key, val any) context.Context {
	return context.WithValue(ctx, key, val)
}

var _, _, _, _ = withUser, isAdmin, audit, authenticate
var _, _, _, _ = withTenant, tenant, serverOf, logServer
var _ = with
var _, _, _, _ = reportResult, proxyFor, signed, replacer
